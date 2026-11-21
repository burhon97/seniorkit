package checks

import (
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"regexp"
	"strconv"
	"strings"

	"github.com/burhon97/senior-kit/cli/internal/audit"
	"github.com/burhon97/senior-kit/cli/internal/scan"
)

type scanFile = scan.File

// goFile is one parsed, non-test Go file.
type goFile struct {
	path    string
	fset    *token.FileSet
	file    *ast.File
	imports map[string]string // local name -> import path
}

func (g *goFile) line(n ast.Node) int { return g.fset.Position(n.Pos()).Line }

// parseGo parses every non-test Go file once per audit. Files that do not
// parse are skipped: the compiler reports those better than we can.
func parseGo(in *audit.Input) []*goFile {
	return in.Memo("go/parse", func() any {
		var out []*goFile
		for _, p := range audit.Files(in.Index, []string{"**/*.go"}, nil, false) {
			data, err := in.Index.Read(p, 0)
			if err != nil {
				continue
			}
			fset := token.NewFileSet()
			f, err := parser.ParseFile(fset, p, data, parser.SkipObjectResolution)
			if err != nil {
				continue
			}
			g := &goFile{path: p, fset: fset, file: f, imports: map[string]string{}}
			for _, im := range f.Imports {
				ip, _ := strconv.Unquote(im.Path.Value)
				name := ip[strings.LastIndex(ip, "/")+1:]
				if ip == "math/rand/v2" {
					name = "rand"
				}
				if im.Name != nil {
					name = im.Name.Name
				}
				g.imports[name] = ip
			}
			out = append(out, g)
		}
		return out
	}).([]*goFile)
}

// goCheck builds a check that visits every parsed Go file.
func goCheck(m audit.Meta, visit func(c *audit.Check, g *goFile) []audit.Finding) *audit.Check {
	m.Source = "go"
	c := &audit.Check{Meta: m, Applies: func(in *audit.Input) bool { return in.HasPack("go") }}
	c.Run = func(ctx context.Context, in *audit.Input) ([]audit.Finding, error) {
		var out []audit.Finding
		for _, g := range parseGo(in) {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			out = append(out, visit(c, g)...)
		}
		return out, nil
	}
	return c
}

// pkgCall reports whether call is pkg.Name(...) for an import of path.
func (g *goFile) pkgCall(call *ast.CallExpr, path string, names ...string) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	if !ok || g.imports[id.Name] != path {
		return false
	}
	for _, n := range names {
		if sel.Sel.Name == n {
			return true
		}
	}
	return len(names) == 0
}

var sqlMethods = map[string]bool{
	"Query": true, "QueryRow": true, "QueryContext": true, "QueryRowContext": true,
	"Exec": true, "ExecContext": true, "Prepare": true, "PrepareContext": true,
	"Queryx": true, "QueryRowx": true, "Get": true, "Select": true, "GetContext": true, "SelectContext": true,
}

// sqlxDestMethods are sqlx's scan-into-destination calls: Get(&dest, query,
// args...). Their names are common outside SQL (http.Get, cache.Get), so
// they count only when a destination pointer comes before the query.
var sqlxDestMethods = map[string]bool{"Get": true, "Select": true, "GetContext": true, "SelectContext": true}

// sqlArg returns the query argument: the second one for *Context methods
// and for drivers such as pgx that take a context first, else the first.
// For sqlx's Get and Select it is the argument after the &dest pointer.
func sqlArg(method string, args []ast.Expr) ast.Expr {
	if len(args) == 0 {
		return nil
	}
	i := 0
	if strings.HasSuffix(method, "Context") || isContext(args[0]) {
		i = 1
	}
	if sqlxDestMethods[method] {
		if i >= len(args) || !isAddressOf(args[i]) {
			return nil
		}
		i++
	}
	if i >= len(args) {
		return nil
	}
	return args[i]
}

func isAddressOf(e ast.Expr) bool {
	u, ok := e.(*ast.UnaryExpr)
	return ok && u.Op == token.AND
}

// isContext recognizes the usual context arguments: ctx, context.X(), r.Context().
func isContext(e ast.Expr) bool {
	switch x := e.(type) {
	case *ast.Ident:
		return x.Name == "ctx" || strings.HasSuffix(x.Name, "Ctx")
	case *ast.CallExpr:
		if sel, ok := x.Fun.(*ast.SelectorExpr); ok {
			if id, ok := sel.X.(*ast.Ident); ok && id.Name == "context" {
				return true
			}
			return sel.Sel.Name == "Context"
		}
	}
	return false
}

func isStringLit(e ast.Expr) bool {
	b, ok := e.(*ast.BasicLit)
	return ok && b.Kind == token.STRING
}

// built reports an expression that builds SQL from values: fmt.Sprintf, or
// string concatenation with a non-literal operand, directly or through a
// local variable assigned that way.
func (g *goFile) built(e ast.Expr, tainted map[string]bool) bool {
	switch x := e.(type) {
	case *ast.CallExpr:
		return g.pkgCall(x, "fmt", "Sprintf", "Sprint")
	case *ast.BinaryExpr:
		if x.Op != token.ADD {
			return false
		}
		if g.built(x.X, tainted) || g.built(x.Y, tainted) {
			return true
		}
		return !isStringLit(x.X) || !isStringLit(x.Y) // "a" + "b" is constant
	case *ast.Ident:
		return tainted[x.Name]
	case *ast.ParenExpr:
		return g.built(x.X, tainted)
	}
	return false
}

func goChecks() []*audit.Check {
	meta := func(id string, sev audit.Severity, conf float64, title, fix string) audit.Meta {
		return audit.Meta{ID: id, Category: audit.Security, Severity: sev, Confidence: conf, Title: title, Fix: fix}
	}
	return []*audit.Check{
		goCheck(meta("go.sql-string-build", audit.High, 0.9, "SQL built with fmt.Sprintf or string concatenation",
			"Pass values as query parameters ($1, ?) instead; for identifiers, choose from a fixed allowlist."),
			func(c *audit.Check, g *goFile) []audit.Finding {
				var out []audit.Finding
				for _, d := range g.file.Decls {
					fn, ok := d.(*ast.FuncDecl)
					if !ok || fn.Body == nil {
						continue
					}
					tainted := map[string]bool{}
					ast.Inspect(fn.Body, func(n ast.Node) bool {
						switch x := n.(type) {
						case *ast.AssignStmt:
							for i, lhs := range x.Lhs {
								if id, ok := lhs.(*ast.Ident); ok && i < len(x.Rhs) {
									tainted[id.Name] = g.built(x.Rhs[i], tainted) || (x.Tok == token.ADD_ASSIGN && tainted[id.Name])
								}
							}
						case *ast.CallExpr:
							sel, ok := x.Fun.(*ast.SelectorExpr)
							if !ok || !sqlMethods[sel.Sel.Name] {
								return true
							}
							if a := sqlArg(sel.Sel.Name, x.Args); a != nil && g.built(a, tainted) {
								out = append(out, c.Finding(g.path, g.line(x)))
							}
						}
						return true
					})
				}
				return out
			}),
		goCheck(meta("go.insecure-skip-verify", audit.High, 1, "TLS certificate verification is disabled",
			"Remove InsecureSkipVerify; for a private CA, add its certificate to tls.Config.RootCAs."),
			func(c *audit.Check, g *goFile) []audit.Finding {
				var out []audit.Finding
				ast.Inspect(g.file, func(n ast.Node) bool {
					kv, ok := n.(*ast.KeyValueExpr)
					if !ok {
						return true
					}
					k, ok1 := kv.Key.(*ast.Ident)
					v, ok2 := kv.Value.(*ast.Ident)
					if ok1 && ok2 && k.Name == "InsecureSkipVerify" && v.Name == "true" {
						out = append(out, c.Finding(g.path, g.line(kv)))
					}
					return true
				})
				return out
			}),
		goCheck(meta("go.weak-rand-token", audit.Medium, 0.7, "math/rand used to generate a token or secret",
			"Use crypto/rand (rand.Read or rand.Text) for tokens, keys, salts, and session ids."),
			func(c *audit.Check, g *goFile) []audit.Finding {
				usesRand := false
				for _, p := range g.imports {
					usesRand = usesRand || p == "math/rand" || p == "math/rand/v2"
				}
				if !usesRand {
					return nil
				}
				var out []audit.Finding
				for _, d := range g.file.Decls {
					fn, ok := d.(*ast.FuncDecl)
					if !ok || fn.Body == nil {
						continue
					}
					inSecretFn := secretNameRe.MatchString(fn.Name.Name)
					ast.Inspect(fn.Body, func(n ast.Node) bool {
						call, ok := n.(*ast.CallExpr)
						if !ok {
							return true
						}
						if (g.pkgCall(call, "math/rand") || g.pkgCall(call, "math/rand/v2")) && inSecretFn {
							out = append(out, c.Finding(g.path, g.line(call)))
							return false
						}
						return true
					})
				}
				return out
			}),
		goCheck(meta("go.shell-exec", audit.High, 0.9, "Shell command built from a variable",
			"Call the program directly with exec.Command(name, args...) and validate the arguments; never pass input to `sh -c`."),
			func(c *audit.Check, g *goFile) []audit.Finding {
				var out []audit.Finding
				ast.Inspect(g.file, func(n ast.Node) bool {
					call, ok := n.(*ast.CallExpr)
					if !ok || !g.pkgCall(call, "os/exec", "Command", "CommandContext") {
						return true
					}
					args := call.Args
					if sel := call.Fun.(*ast.SelectorExpr); sel.Sel.Name == "CommandContext" && len(args) > 0 {
						args = args[1:]
					}
					if len(args) >= 3 && litIn(args[0], "sh", "bash", "zsh", "/bin/sh", "/bin/bash") && litIn(args[1], "-c") && !isStringLit(args[2]) {
						out = append(out, c.Finding(g.path, g.line(call)))
					}
					return true
				})
				return out
			}),
		goCheck(meta("go.server-no-timeouts", audit.Medium, 1, "HTTP server without timeouts",
			"Use an http.Server with ReadHeaderTimeout, ReadTimeout, WriteTimeout, and IdleTimeout instead of http.ListenAndServe."),
			func(c *audit.Check, g *goFile) []audit.Finding {
				var out []audit.Finding
				ast.Inspect(g.file, func(n ast.Node) bool {
					switch x := n.(type) {
					case *ast.CallExpr:
						if g.pkgCall(x, "net/http", "ListenAndServe", "ListenAndServeTLS") {
							out = append(out, c.Finding(g.path, g.line(x)))
						}
					case *ast.CompositeLit:
						sel, ok := x.Type.(*ast.SelectorExpr)
						if !ok || sel.Sel.Name != "Server" {
							return true
						}
						if id, ok := sel.X.(*ast.Ident); !ok || g.imports[id.Name] != "net/http" {
							return true
						}
						if !hasKey(x, "ReadHeaderTimeout", "ReadTimeout") {
							out = append(out, c.Finding(g.path, g.line(x)))
						}
					}
					return true
				})
				return out
			}),
		goCheck(audit.Meta{ID: "go.unchecked-rows-err", Category: audit.Quality, Severity: audit.Low, Confidence: 0.8,
			Title: "rows.Err() not checked after iterating query results",
			Fix:   "Check rows.Err() after the loop; an iteration error otherwise looks like an empty result."},
			func(c *audit.Check, g *goFile) []audit.Finding {
				var out []audit.Finding
				for _, d := range g.file.Decls {
					fn, ok := d.(*ast.FuncDecl)
					if !ok || fn.Body == nil {
						continue
					}
					loops := map[string]ast.Node{}
					checked := map[string]bool{}
					ast.Inspect(fn.Body, func(n ast.Node) bool {
						if f, ok := n.(*ast.ForStmt); ok {
							if v := methodRecv(f.Cond, "Next"); v != "" {
								if _, seen := loops[v]; !seen {
									loops[v] = f
								}
							}
						}
						if call, ok := n.(*ast.CallExpr); ok {
							if v := methodRecv(call, "Err"); v != "" {
								checked[v] = true
							}
						}
						return true
					})
					for v, loop := range loops {
						if !checked[v] {
							out = append(out, c.Finding(g.path, g.line(loop)))
						}
					}
				}
				audit.SortFindings(out)
				return out
			}),
	}
}

var secretNameRe = regexp.MustCompile(`(?i)token|secret|key|password|nonce|salt|otp|session|csrf`)

func litIn(e ast.Expr, vals ...string) bool {
	b, ok := e.(*ast.BasicLit)
	if !ok || b.Kind != token.STRING {
		return false
	}
	s, _ := strconv.Unquote(b.Value)
	for _, v := range vals {
		if s == v {
			return true
		}
	}
	return false
}

func hasKey(lit *ast.CompositeLit, keys ...string) bool {
	for _, el := range lit.Elts {
		kv, ok := el.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		if id, ok := kv.Key.(*ast.Ident); ok {
			for _, k := range keys {
				if id.Name == k {
					return true
				}
			}
		}
	}
	return false
}

// methodRecv returns v for an expression v.method(), else "".
func methodRecv(e ast.Expr, method string) string {
	call, ok := e.(*ast.CallExpr)
	if !ok {
		return ""
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != method {
		return ""
	}
	if id, ok := sel.X.(*ast.Ident); ok {
		return id.Name
	}
	return ""
}
