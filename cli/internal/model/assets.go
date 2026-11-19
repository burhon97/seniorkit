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

// Skill is a rendered Claude Code skill.
type Skill struct {
	Pack   string
	ID     string
	Body   string
	Role   string   // the side whose agents load it
	Agents []string // agent kinds that load it (pack.Agent*)
}

// conditional is a pack entry with a compiled condition and text template.
type conditional struct {
	pack string
	when Expr
	text *template.Template
}

// Assets holds the compiled verify commands, audits, and skills of every pack.
type Assets struct {
	verify []verifyEntry
	audits []auditEntry
	skills []skillEntry
	roles  []roleEntry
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

type skillEntry struct {
	conditional
	id     string
	role   string
	agents []string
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
		for _, s := range p.Skills {
			c, err := compile(p.ID, "skill "+s.ID, s.When, s.Body)
			if err != nil {
				errs = append(errs, err)
				continue
			}
			a.skills = append(a.skills, skillEntry{c, s.ID, s.Role, s.AgentKinds()})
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

// Skills renders the skills selected for the applied packs.
func (a *Assets) Skills(applied []string, d Data) ([]Skill, error) {
	var out []Skill
	for _, v := range a.skills {
		if !v.selected(applied, d.Facets) {
			continue
		}
		s, err := v.render(d)
		if err != nil {
			return nil, err
		}
		out = append(out, Skill{Pack: v.pack, ID: v.id, Body: s, Role: v.role, Agents: v.agents})
	}
	return out, nil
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
