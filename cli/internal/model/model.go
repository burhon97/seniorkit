// Package model is SeniorKit's single rule model: every pack's rules, with
// compiled conditions, selected against detected facets and rendered to text
// for any target (CLAUDE.md, AGENTS.md).
package model

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"text/template"

	"github.com/burhon97/seniorkit/cli/internal/pack"
)

// Sections in render order.
var Sections = []string{"stack", "commands", "architecture", "security", "testing"}

// Targets a rule can render to.
const (
	TargetClaude = "claude"
	TargetAgents = "agents"
)

// Rule is a pack rule with its condition and text template compiled.
type Rule struct {
	pack.Rule
	Pack string
	// order is the rule's position across all packs (packs by id, then
	// declaration order), so pack authors control reading order.
	order int
	when  Expr
	text  *template.Template
}

// Model holds the compiled rules of every pack.
type Model struct {
	rules []*Rule
}

// Data is what rule text templates can reference.
type Data struct {
	Facets    map[string][]string
	GoVersion string
}

// New compiles the rules of packs. It rejects duplicate ids across packs,
// malformed conditions or templates, and conditions naming facets no pack
// declares (so a typo cannot silently evaluate to false).
func New(packs []*pack.Pack) (*Model, error) {
	known := knownFacets(packs)

	var errs []error
	seen := map[string]string{}
	m := &Model{}
	for _, p := range packs {
		for _, pr := range p.Rules {
			if other, dup := seen[pr.ID]; dup {
				errs = append(errs, fmt.Errorf("rule %s: defined in packs %s and %s", pr.ID, other, p.ID))
				continue
			}
			seen[pr.ID] = p.ID

			when, err := Compile(pr.When)
			if err != nil {
				errs = append(errs, fmt.Errorf("rule %s: when: %w", pr.ID, err))
				continue
			}
			for _, f := range FacetNames(when) {
				if !known[f] {
					errs = append(errs, fmt.Errorf("rule %s: when references unknown facet %q", pr.ID, f))
				}
			}
			tmpl, err := template.New(pr.ID).Funcs(funcs(nil)).Option("missingkey=error").Parse(pr.Text)
			if err != nil {
				errs = append(errs, fmt.Errorf("rule %s: text: %w", pr.ID, err))
				continue
			}
			m.rules = append(m.rules, &Rule{Rule: pr, Pack: p.ID, order: len(m.rules), when: when, text: tmpl})
		}
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return m, nil
}

// Select returns the rules of the applied packs whose condition holds and
// that render to target, ordered by section, then pack, then declaration.
func (m *Model) Select(applied []string, facets map[string][]string, target string) []*Rule {
	var out []*Rule
	for _, r := range m.rules {
		if !slices.Contains(applied, r.Pack) || !r.renders(target) || !r.when.Eval(facets) {
			continue
		}
		out = append(out, r)
	}
	// A pack's "run the ... commands above" rule needs commands above it: a
	// package.json without test, lint, or typecheck scripts lists none.
	verify := func(r *Rule) bool {
		return r.Section == "commands" && strings.HasSuffix(r.ID, ".commands.verify") && strings.Contains(r.Text, " above")
	}
	listed := map[string]bool{}
	for _, r := range out {
		if r.Section == "commands" && !verify(r) {
			listed[r.Pack] = true
		}
	}
	out = slices.DeleteFunc(out, func(r *Rule) bool { return verify(r) && !listed[r.Pack] })
	slices.SortFunc(out, func(a, b *Rule) int {
		if c := slices.Index(Sections, a.Section) - slices.Index(Sections, b.Section); c != 0 {
			return c
		}
		return a.order - b.order
	})
	return out
}

func (r *Rule) renders(target string) bool {
	return r.Targets == "" || r.Targets == "both" || r.Targets == target
}

// Render executes the rule text against d.
func (r *Rule) Render(d Data) (string, error) {
	var b strings.Builder
	t, err := r.text.Clone()
	if err != nil {
		return "", err
	}
	if err := t.Funcs(funcs(d.Facets)).Execute(&b, d); err != nil {
		return "", fmt.Errorf("rule %s: %w", r.ID, err)
	}
	return strings.TrimSpace(b.String()), nil
}

func funcs(facets map[string][]string) template.FuncMap {
	return template.FuncMap{
		// run turns a package.json script name into the command for the
		// detected package manager.
		"run": func(script string) string { return runScript(facets["package_manager"], script) },
		// py runs a Python tool inside the project's environment, e.g.
		// "uv run pytest" or "python -m pytest".
		"py": func(cmd string) string { return pyRun(facets["package_manager"], cmd) },
		// jvm runs a build goal with the project's Java build tool: the Maven
		// arguments or the Gradle ones, through the wrapper when it is committed,
		// e.g. "./mvnw verify" or "gradle check".
		"jvm": func(maven, gradle string) string { return jvmRun(facets["build"], facets["wrapper"], maven, gradle) },
		// facet joins a facet's values for display, e.g. "chi" or "jest, vitest".
		"facet": func(name string) string { return strings.Join(facets[name], ", ") },
		// has reports whether a facet holds a value.
		"has": func(name, value string) bool { return slices.Contains(facets[name], value) },
	}
}

// jsManagers are the package_manager values runScript knows; a monorepo
// can also hold Python ones.
var jsManagers = []string{"bun", "npm", "pnpm", "yarn"}

func runScript(pms []string, script string) string {
	pm := "npm"
	if i := slices.IndexFunc(pms, func(p string) bool { return slices.Contains(jsManagers, p) }); i >= 0 {
		pm = pms[i]
	}
	switch pm {
	case "pnpm", "yarn":
		return pm + " " + script
	case "bun":
		return "bun run " + script
	default:
		if script == "test" || script == "start" {
			return "npm " + script
		}
		return "npm run " + script
	}
}

// jvmRun picks Gradle when the package builds only with Gradle, or with
// both tools and only the Gradle wrapper; Maven otherwise.
func jvmRun(builds, wrappers []string, maven, gradle string) string {
	useGradle := slices.Contains(builds, "gradle") &&
		(!slices.Contains(builds, "maven") || slices.Contains(wrappers, "gradlew") && !slices.Contains(wrappers, "mvnw"))
	if useGradle {
		if slices.Contains(wrappers, "gradlew") {
			return "./gradlew " + gradle
		}
		return "gradle " + gradle
	}
	if slices.Contains(wrappers, "mvnw") {
		return "./mvnw " + maven
	}
	return "mvn " + maven
}

// pyRunners are the Python package managers that run tools in the project
// environment, in order of preference when a project shows several.
var pyRunners = []string{"uv", "poetry", "pdm", "pipenv"}

func pyRun(pms []string, cmd string) string {
	for _, r := range pyRunners {
		if slices.Contains(pms, r) {
			return r + " run " + cmd
		}
	}
	if strings.HasPrefix(cmd, "python ") {
		return cmd // already a Python invocation, e.g. "python manage.py check"
	}
	return "python -m " + cmd
}
