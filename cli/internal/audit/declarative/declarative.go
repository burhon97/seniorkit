// Package declarative builds audit checks from the checks a pack declares
// in pack.yaml, so a stack's checks need no Go code.
package declarative

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/burhon97/senior-kit/cli/internal/audit"
	"github.com/burhon97/senior-kit/cli/internal/model"
	"github.com/burhon97/senior-kit/cli/internal/pack"
	"github.com/burhon97/senior-kit/cli/internal/scan"
)

// FromPacks compiles every declared check. Conditions may only name facets
// some pack declares, as for rules.
func FromPacks(packs []*pack.Pack) ([]*audit.Check, error) {
	known := map[string]bool{}
	for _, p := range packs {
		for _, fr := range p.Detect.Facets {
			known[fr.Facet] = true
		}
	}
	var out []*audit.Check
	var errs []error
	for _, p := range packs {
		for _, pc := range p.Checks {
			c, err := compile(p.ID, pc, known)
			if err != nil {
				errs = append(errs, fmt.Errorf("pack %s: check %s: %w", p.ID, pc.ID, err))
				continue
			}
			out = append(out, c)
		}
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return out, nil
}

func compile(packID string, pc pack.Check, known map[string]bool) (*audit.Check, error) {
	conf := pc.Confidence
	if conf == 0 {
		conf = 1
	}
	c := &audit.Check{Meta: audit.Meta{
		ID: pc.ID, Category: audit.Category(pc.Category), Severity: audit.Severity(pc.Severity), Confidence: conf,
		Title: pc.Title, Fix: pc.Fix, Experimental: pc.Experimental, Source: packID,
	}}
	if err := c.Validate(); err != nil {
		return nil, err
	}
	when, err := model.Compile(pc.When)
	if err != nil {
		return nil, fmt.Errorf("when: %w", err)
	}
	for _, f := range model.FacetNames(when) {
		if !known[f] {
			return nil, fmt.Errorf("when references unknown facet %q", f)
		}
	}
	c.Applies = func(in *audit.Input) bool { return in.HasPack(packID) && when.Eval(in.Facets) }

	switch {
	case pc.Regex != nil:
		c.Run, err = regexRun(c, pc.Regex)
	case pc.AbsentRegex != nil:
		var fn func(audit.Scope) ([]audit.Finding, error)
		if fn, err = absentRegexRun(c, pc.AbsentRegex); err == nil {
			c.Run = perScope(packID, when, fn)
		}
	case len(pc.AbsentFile) > 0:
		c.Run = perScope(packID, when, absentFileRun(c, pc.AbsentFile))
	case pc.JSONPath != nil:
		c.Run = perScope(packID, when, jsonPathRun(c, *pc.JSONPath))
	case pc.ManifestDep != nil:
		c.Run = perScope(packID, when, manifestDepRun(c, *pc.ManifestDep))
	default:
		err = errors.New("no detector")
	}
	return c, err
}

type runFunc = func(context.Context, *audit.Input) ([]audit.Finding, error)

// perScope runs a package-level check (manifests, config files) in every
// package the check applies to, so each workspace of a monorepo is checked
// against its own files, with paths relative to it.
func perScope(packID string, when model.Expr, fn func(audit.Scope) ([]audit.Finding, error)) runFunc {
	return func(_ context.Context, in *audit.Input) ([]audit.Finding, error) {
		var out []audit.Finding
		for _, s := range in.Scopes() {
			if !s.HasPack(packID) || !when.Eval(s.Facets) {
				continue
			}
			fs, err := fn(s)
			if err != nil {
				return nil, err
			}
			for _, f := range fs {
				f.File = s.Path(f.File)
				out = append(out, f)
			}
		}
		return out, nil
	}
}

func regexRun(c *audit.Check, r *pack.Regex) (runFunc, error) {
	re, err := regexp.Compile(r.Pattern)
	if err != nil {
		return nil, fmt.Errorf("regex.pattern: %w", err)
	}
	var unless *regexp.Regexp
	if r.Unless != "" {
		if unless, err = regexp.Compile(r.Unless); err != nil {
			return nil, fmt.Errorf("regex.unless: %w", err)
		}
	}
	return func(ctx context.Context, in *audit.Input) ([]audit.Finding, error) {
		files := audit.Files(in.Index, r.Files, r.Exclude, r.Tests)
		if unless != nil {
			files = slices.DeleteFunc(files, func(f string) bool { return audit.Contains(in.Index, f, unless) })
		}
		ms, err := audit.Grep(ctx, in.Index, files, re)
		if err != nil {
			return nil, err
		}
		if r.IgnoreComments {
			ms = slices.DeleteFunc(ms, func(m audit.Match) bool { return commentLine(in.Index, m) })
		}
		if !r.Tests {
			ms = dropRustTestCode(in.Index, ms)
		}
		out := make([]audit.Finding, 0, len(ms))
		for _, m := range ms {
			out = append(out, c.Finding(m.File, m.Line))
		}
		return out, nil
	}, nil
}

// dropRustTestCode removes matches inside #[cfg(test)] items of Rust files:
// Rust keeps unit tests in the file they test, so IsTestFile cannot skip them.
func dropRustTestCode(idx *scan.FileIndex, ms []audit.Match) []audit.Match {
	ranges := map[string][][2]int{}
	return slices.DeleteFunc(ms, func(m audit.Match) bool {
		if !strings.HasSuffix(m.File, ".rs") {
			return false
		}
		r, ok := ranges[m.File]
		if !ok {
			if data, err := idx.Read(m.File, 0); err == nil {
				r = audit.RustTestLines(data)
			}
			ranges[m.File] = r
		}
		return audit.InRanges(r, m.Line)
	})
}

var commentRe = regexp.MustCompile(`^\s*(?:#|//|/\*|\*)`)

// commentLine reports whether the matched line holds only a comment.
func commentLine(idx *scan.FileIndex, m audit.Match) bool {
	data, err := idx.Read(m.File, 0)
	if err != nil {
		return false
	}
	lines := strings.Split(string(data), "\n")
	return m.Line >= 1 && m.Line <= len(lines) && commentRe.MatchString(lines[m.Line-1])
}

func absentRegexRun(c *audit.Check, r *pack.Regex) (func(audit.Scope) ([]audit.Finding, error), error) {
	re, err := regexp.Compile(r.Pattern)
	if err != nil {
		return nil, fmt.Errorf("absent_regex.pattern: %w", err)
	}
	return func(in audit.Scope) ([]audit.Finding, error) {
		for _, f := range audit.Files(in.Index, r.Files, nil, true) {
			if audit.Contains(in.Index, f, re) {
				return nil, nil
			}
		}
		return []audit.Finding{c.Finding("", 0)}, nil
	}, nil
}

// absentFileRun reports a package with none of the files, which may also
// sit at the repository root (shared tool config in a monorepo).
func absentFileRun(c *audit.Check, globs []string) func(audit.Scope) ([]audit.Finding, error) {
	has := func(idx *scan.FileIndex) bool {
		return idx != nil && slices.ContainsFunc(idx.Files(), func(f scan.File) bool { return audit.MatchAny(globs, f.Path) })
	}
	return func(s audit.Scope) ([]audit.Finding, error) {
		if has(s.Index) || has(s.Index.Parent()) {
			return nil, nil
		}
		return []audit.Finding{c.Finding("", 0)}, nil
	}
}

func jsonPathRun(c *audit.Check, ref pack.JSONRef) func(audit.Scope) ([]audit.Finding, error) {
	return func(in audit.Scope) ([]audit.Finding, error) {
		if !in.Index.Has(ref.File) {
			return nil, nil // no such file: nothing to check
		}
		data, err := in.Index.Read(ref.File, 0)
		if err != nil {
			return nil, err
		}
		var doc any
		if err := json.Unmarshal(data, &doc); err != nil {
			return nil, fmt.Errorf("%s: %w", ref.File, err)
		}
		for _, k := range strings.Split(ref.Path, ".") {
			m, ok := doc.(map[string]any)
			if !ok {
				doc = nil
				break
			}
			doc = m[k]
		}
		if doc == nil {
			return []audit.Finding{c.Finding(ref.File, 0)}, nil
		}
		return nil, nil
	}
}

func manifestDepRun(c *audit.Check, deps pack.Deps) func(audit.Scope) ([]audit.Finding, error) {
	return func(in audit.Scope) ([]audit.Finding, error) {
		var out []audit.Finding
		if pj := in.Index.Manifests.PackageJSON; pj != nil {
			for _, name := range deps.NPM {
				_, dep := pj.Dependencies[name]
				_, dev := pj.DevDependencies[name]
				if dep || dev {
					out = append(out, c.FindingMsg("package.json", lineOf(in.Index, "package.json", `"`+name+`"`), c.Title+": "+name))
				}
			}
		}
		if gm := in.Index.Manifests.GoMod; gm != nil {
			for _, mod := range deps.Go {
				for _, req := range gm.Requires {
					if req == mod || strings.HasPrefix(req, mod+"/") {
						out = append(out, c.FindingMsg("go.mod", lineOf(in.Index, "go.mod", req+" "), c.Title+": "+req))
					}
				}
			}
		}
		if py := in.Index.Manifests.Python; py != nil {
			for _, name := range deps.Python {
				if py.HasDep(name) {
					file, line := py.DepLine(in.Index, name)
					out = append(out, c.FindingMsg(file, line, c.Title+": "+scan.NormalizePyName(name)))
				}
			}
		}
		return out, nil
	}
}

// lineOf returns the 1-based line of the first occurrence of s, or 0.
func lineOf(idx *scan.FileIndex, file, s string) int {
	data, err := idx.Read(file, 0)
	if err != nil {
		return 0
	}
	i := bytes.Index(data, []byte(s))
	if i < 0 {
		return 0
	}
	return 1 + bytes.Count(data[:i], []byte("\n"))
}
