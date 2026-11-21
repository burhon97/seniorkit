package model

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"text/template"

	"github.com/burhon97/senior-kit/cli/internal/pack"
)

// Command is a resolved verify command, run without a shell.
type Command struct {
	Pack string
	Name string
	Argv []string
	// Args are globs whose matching files the hook appends to Argv.
	Args []string
	// Dir is the workspace directory to run in, relative to the root.
	Dir string
}

func (c Command) String() string { return inDir(c.Dir, strings.Join(c.Argv, " ")) }

// Audit is a resolved dependency audit.
type Audit struct {
	Pack   string
	Argv   []string
	Format string
	Files  []string
	Dir    string // as for Command
}

func (a Audit) String() string { return inDir(a.Dir, strings.Join(a.Argv, " ")) }

func inDir(dir, cmd string) string {
	if dir == "" {
		return cmd
	}
	return "cd " + dir + " && " + cmd
}

// conditional is a pack entry with a compiled condition and text template.
type conditional struct {
	pack string
	when Expr
	text *template.Template
}

// Assets holds the compiled verify commands, audits, sides, and run conditions of every pack.
type Assets struct {
	skills []skillEntry
	verify []verifyEntry
	audits []auditEntry
	roles  []roleEntry
	runs   []roleEntry // role is unused: the pack runs as an app when the condition holds
}

type roleEntry struct {
	pack string
	role string
	when Expr
}

type verifyEntry struct {
	conditional
	name string
	args []string
}

type auditEntry struct {
	conditional
	format string
	files  []string
}

// NewAssets compiles the non-rule pack entries. Conditions are checked
// against declared facets, as in New.
func NewAssets(packs []*pack.Pack) (*Assets, error) {
	known := knownFacets(packs)
	compile := func(p, where, when, text string) (conditional, error) {
		e, err := Compile(when)
		if err != nil {
			return conditional{}, fmt.Errorf("%s: when: %w", where, err)
		}
		for _, f := range FacetNames(e) {
			if !known[f] {
				return conditional{}, fmt.Errorf("%s: when references unknown facet %q", where, f)
			}
		}
		t, err := template.New(where).Funcs(funcs(nil)).Option("missingkey=error").Parse(text)
		if err != nil {
			return conditional{}, fmt.Errorf("%s: %w", where, err)
		}
		return conditional{pack: p, when: e, text: t}, nil
	}

	a := &Assets{}
	var errs []error
	for _, p := range packs {
		for _, v := range p.Verify {
			c, err := compile(p.ID, p.ID+" verify "+v.Name, v.When, v.Run)
			if err != nil {
				errs = append(errs, err)
				continue
			}
			a.verify = append(a.verify, verifyEntry{c, v.Name, v.Args})
		}
		for i, d := range p.DepAudit {
			c, err := compile(p.ID, fmt.Sprintf("%s dep_audit %d", p.ID, i), d.When, d.Run)
			if err != nil {
				errs = append(errs, err)
				continue
			}
			a.audits = append(a.audits, auditEntry{c, d.Format, d.Files})
		}
		if p.Runs != nil {
			c, err := compile(p.ID, p.ID+" runs", *p.Runs, "")
			if err != nil {
				errs = append(errs, err)
			} else {
				a.runs = append(a.runs, roleEntry{pack: p.ID, when: c.when})
			}
		}
		for _, sk := range p.Skills {
			c, err := compile(p.ID, p.ID+" skill "+sk.Name, sk.When, "")
			if err != nil {
				errs = append(errs, err)
				continue
			}
			a.skills = append(a.skills, skillEntry{Skill: Skill{Pack: p.ID, Name: sk.Name, Core: sk.Core, OnDemand: sk.OnDemand, Side: sk.Side}, when: c.when})
		}
		for _, role := range pack.Roles {
			when, ok := p.Roles[role]
			if !ok {
				continue
			}
			c, err := compile(p.ID, p.ID+" role "+role, when, "")
			if err != nil {
				errs = append(errs, err)
				continue
			}
			a.roles = append(a.roles, roleEntry{p.ID, role, c.when})
		}
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return a, nil
}

func knownFacets(packs []*pack.Pack) map[string]bool {
	known := map[string]bool{}
	for _, p := range packs {
		for _, fr := range p.Detect.Facets {
			known[fr.Facet] = true
		}
	}
	return known
}

func (c conditional) selected(applied []string, facets map[string][]string) bool {
	return slices.Contains(applied, c.pack) && c.when.Eval(facets)
}

func (c conditional) render(d Data) (string, error) {
	var b strings.Builder
	t, err := c.text.Clone()
	if err != nil {
		return "", err
	}
	if err := t.Funcs(funcs(d.Facets)).Execute(&b, d); err != nil {
		return "", fmt.Errorf("%s: %w", t.Name(), err)
	}
	return b.String(), nil
}

// Verify returns the verify commands for the applied packs, in pack order.
func (a *Assets) Verify(applied []string, d Data) ([]Command, error) {
	var out []Command
	for _, v := range a.verify {
		if !v.selected(applied, d.Facets) {
			continue
		}
		s, err := v.render(d)
		if err != nil {
			return nil, err
		}
		out = append(out, Command{Pack: v.pack, Name: v.name, Argv: strings.Fields(s), Args: v.args})
	}
	return out, nil
}

// Audits returns the dependency audits for the applied packs.
func (a *Assets) Audits(applied []string, d Data) ([]Audit, error) {
	var out []Audit
	for _, v := range a.audits {
		if !v.selected(applied, d.Facets) {
			continue
		}
		s, err := v.render(d)
		if err != nil {
			return nil, err
		}
		out = append(out, Audit{Pack: v.pack, Argv: strings.Fields(s), Format: v.format, Files: v.files})
	}
	return out, nil
}

// Skill is a bundled fallback skill that applies to a project.
type Skill struct {
	Pack     string
	Name     string
	Core     []string // agent kinds that preload it
	OnDemand []string // agent kinds that load it when needed
	Side     string   // empty: every side
}

type skillEntry struct {
	Skill
	when Expr
}

// Skills returns the bundled skills of the applied packs whose condition
// holds for these facets, in pack order.
func (a *Assets) Skills(applied []string, facets map[string][]string) []Skill {
	var out []Skill
	for _, s := range a.skills {
		if slices.Contains(applied, s.Pack) && s.when.Eval(facets) {
			out = append(out, s.Skill)
		}
	}
	return out
}

// Runs reports whether an applied pack says the project runs as an app or
// API for these facets, so the team needs a QA engineer.
func (a *Assets) Runs(applied []string, facets map[string][]string) bool {
	for _, r := range a.runs {
		if slices.Contains(applied, r.pack) && r.when.Eval(facets) {
			return true
		}
	}
	return false
}

// Roles returns the project sides the applied packs provide for these
// facets, in pack.Roles order (frontend, backend, mobile, smart-contract).
func (a *Assets) Roles(applied []string, facets map[string][]string) []string {
	var out []string
	for _, role := range pack.Roles {
		for _, r := range a.roles {
			if r.role == role && slices.Contains(applied, r.pack) && r.when.Eval(facets) {
				out = append(out, role)
				break
			}
		}
	}
	return out
}
