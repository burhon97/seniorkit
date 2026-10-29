package model

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
)

// Expr is a compiled facet expression. Grammar:
//
//	expr    = and { "||" and }
//	and     = unary { "&&" unary }
//	unary   = "!" unary | primary
//	primary = "(" expr ")" | ident [ ("==" | "!=") string | "in" "[" string { "," string } "]" ]
//
// A bare ident is true when the facet has any value. `f == "v"` is true when
// facet f contains v; `f in [...]` when it contains any listed value.
type Expr interface {
	Eval(facets map[string][]string) bool
	facetNames(out map[string]bool)
}

// Compile parses src. An empty expression always evaluates to true.
func Compile(src string) (Expr, error) {
	if strings.TrimSpace(src) == "" {
		return always{}, nil
	}
	toks, err := lex(src)
	if err != nil {
		return nil, err
	}
	p := &parser{toks: toks}
	e, err := p.or()
	if err != nil {
		return nil, err
	}
	if p.pos != len(p.toks) {
		return nil, fmt.Errorf("unexpected %q at position %d", p.toks[p.pos].text, p.toks[p.pos].at)
	}
	return e, nil
}

// FacetNames returns every facet the expression references.
func FacetNames(e Expr) []string {
	m := map[string]bool{}
	e.facetNames(m)
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

type always struct{}

func (always) Eval(map[string][]string) bool { return true }
func (always) facetNames(map[string]bool)    {}

type or struct{ l, r Expr }

func (e or) Eval(f map[string][]string) bool { return e.l.Eval(f) || e.r.Eval(f) }
func (e or) facetNames(m map[string]bool)    { e.l.facetNames(m); e.r.facetNames(m) }

type and struct{ l, r Expr }

func (e and) Eval(f map[string][]string) bool { return e.l.Eval(f) && e.r.Eval(f) }
func (e and) facetNames(m map[string]bool)    { e.l.facetNames(m); e.r.facetNames(m) }

type not struct{ e Expr }

func (e not) Eval(f map[string][]string) bool { return !e.e.Eval(f) }
func (e not) facetNames(m map[string]bool)    { e.e.facetNames(m) }

// facetTest covers bare, ==, !=, and in: true when the facet holds any of
// values (or, with no values, any value at all), inverted by negate.
type facetTest struct {
	facet  string
	values []string
	negate bool
}

func (e facetTest) Eval(f map[string][]string) bool {
	got := f[e.facet]
	hit := len(got) > 0
	if len(e.values) > 0 {
		hit = slices.ContainsFunc(e.values, func(v string) bool { return slices.Contains(got, v) })
	}
	return hit != e.negate
}
func (e facetTest) facetNames(m map[string]bool) { m[e.facet] = true }

type tokKind int

const (
	tIdent tokKind = iota
	tString
	tOp // == != && || ! ( ) [ ] ,
)

type token struct {
	kind tokKind
	text string
	at   int
}

func lex(src string) ([]token, error) {
	var toks []token
	for i := 0; i < len(src); {
		c := src[i]
		switch {
		case c == ' ' || c == '\t' || c == '\n':
			i++
		case c == '"':
			end := strings.IndexByte(src[i+1:], '"')
			if end < 0 {
				return nil, fmt.Errorf("unterminated string at position %d", i)
			}
			toks = append(toks, token{tString, src[i+1 : i+1+end], i})
			i += end + 2
		case strings.HasPrefix(src[i:], "==") || strings.HasPrefix(src[i:], "!=") ||
			strings.HasPrefix(src[i:], "&&") || strings.HasPrefix(src[i:], "||"):
			toks = append(toks, token{tOp, src[i : i+2], i})
			i += 2
		case strings.ContainsRune("!()[],", rune(c)):
			toks = append(toks, token{tOp, string(c), i})
			i++
		case unicode.IsLetter(rune(c)) || c == '_':
			j := i
			for j < len(src) && (unicode.IsLetter(rune(src[j])) || unicode.IsDigit(rune(src[j])) || src[j] == '_') {
				j++
			}
			toks = append(toks, token{tIdent, src[i:j], i})
			i = j
		default:
			return nil, fmt.Errorf("unexpected character %q at position %d", c, i)
		}
	}
	return toks, nil
}

type parser struct {
	toks []token
	pos  int
}

func (p *parser) peek(text string) bool {
	return p.pos < len(p.toks) && p.toks[p.pos].kind != tString && p.toks[p.pos].text == text
}

func (p *parser) expect(kind tokKind, text string) (token, error) {
	if p.pos >= len(p.toks) {
		return token{}, fmt.Errorf("unexpected end of expression, want %s", describe(kind, text))
	}
	t := p.toks[p.pos]
	if t.kind != kind || (text != "" && t.text != text) {
		return token{}, fmt.Errorf("unexpected %q at position %d, want %s", t.text, t.at, describe(kind, text))
	}
	p.pos++
	return t, nil
}

func describe(kind tokKind, text string) string {
	switch {
	case text != "":
		return fmt.Sprintf("%q", text)
	case kind == tString:
		return "a quoted string"
	default:
		return "a facet name"
	}
}

func (p *parser) or() (Expr, error) {
	l, err := p.and()
	if err != nil {
		return nil, err
	}
	for p.peek("||") {
		p.pos++
		r, err := p.and()
		if err != nil {
			return nil, err
		}
		l = or{l, r}
	}
	return l, nil
}

func (p *parser) and() (Expr, error) {
	l, err := p.unary()
	if err != nil {
		return nil, err
	}
	for p.peek("&&") {
		p.pos++
		r, err := p.unary()
		if err != nil {
			return nil, err
		}
		l = and{l, r}
	}
	return l, nil
}

func (p *parser) unary() (Expr, error) {
	if p.peek("!") {
		p.pos++
		e, err := p.unary()
		if err != nil {
			return nil, err
		}
		return not{e}, nil
	}
	return p.primary()
}

func (p *parser) primary() (Expr, error) {
	if p.peek("(") {
		p.pos++
		e, err := p.or()
		if err != nil {
			return nil, err
		}
		if _, err := p.expect(tOp, ")"); err != nil {
			return nil, err
		}
		return e, nil
	}
	id, err := p.expect(tIdent, "")
	if err != nil {
		return nil, err
	}
	switch {
	case p.peek("==") || p.peek("!="):
		negate := p.toks[p.pos].text == "!="
		p.pos++
		s, err := p.expect(tString, "")
		if err != nil {
			return nil, err
		}
		return facetTest{facet: id.text, values: []string{s.text}, negate: negate}, nil
	case p.pos < len(p.toks) && p.toks[p.pos].kind == tIdent && p.toks[p.pos].text == "in":
		p.pos++
		if _, err := p.expect(tOp, "["); err != nil {
			return nil, err
		}
		var values []string
		for {
			s, err := p.expect(tString, "")
			if err != nil {
				return nil, err
			}
			values = append(values, s.text)
			if !p.peek(",") {
				break
			}
			p.pos++
		}
		if _, err := p.expect(tOp, "]"); err != nil {
			return nil, err
		}
		return facetTest{facet: id.text, values: values}, nil
	}
	return facetTest{facet: id.text}, nil
}
