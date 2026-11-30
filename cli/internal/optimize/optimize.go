// Package optimize prepares /seniorkit:optimize. It works out which
// optimization areas apply to a project and which members of the agent team
// own each, collects cheap, deterministic leads (signals) for the agents to
// verify instead of rediscovering them, and measures a baseline that the
// command compares against after its changes. It never edits the project.
package optimize

import (
	"context"
	"fmt"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/burhon97/senior-kit/cli/internal/detect"
	"github.com/burhon97/senior-kit/cli/internal/generate"
	"github.com/burhon97/senior-kit/cli/internal/hook"
	"github.com/burhon97/senior-kit/cli/internal/pack"
	"github.com/burhon97/senior-kit/cli/internal/render"
	"github.com/burhon97/senior-kit/cli/internal/run"
	"github.com/burhon97/senior-kit/cli/internal/scan"
)

// Area is one part of a project the command can optimize.
type Area string

// The optimization areas, in the order the command reports them.
const (
	Architecture Area = "architecture"
	Performance  Area = "performance"
	Frontend     Area = "frontend"
	Backend      Area = "backend"
	Database     Area = "database"
	Build        Area = "build"
	Dependencies Area = "dependencies"
	Deployment   Area = "deployment"
)

// Areas lists every area in report order.
var Areas = []Area{Architecture, Performance, Frontend, Backend, Database, Build, Dependencies, Deployment}

// All selects every relevant area, as no scope does.
const All = "all"

// ParseScope reads the scopes the user typed ("frontend", "build
// deployment", "backend,database", or "all"). It returns nil for the
// default: every area that applies to the project.
func ParseScope(args []string) ([]Area, error) {
	var out []Area
	for _, a := range args {
		for _, s := range strings.FieldsFunc(strings.ToLower(a), func(r rune) bool { return r == ',' || r == ' ' }) {
			if s == All {
				return nil, nil
			}
			ar := Area(s)
			if !slices.Contains(Areas, ar) {
				return nil, fmt.Errorf("unknown scope %q: want %s, or %s", s, areaList(), All)
			}
			if !slices.Contains(out, ar) {
				out = append(out, ar)
			}
		}
	}
	return out, nil
}

func areaList() string {
	names := make([]string, len(Areas))
	for i, a := range Areas {
		names[i] = string(a)
	}
	return strings.Join(names, ", ")
}

// Signal is a deterministic lead: something a static look at the files
// found that often costs time, size, or money. It is not a finding: the
// agent confirms it in context before changing anything.
type Signal struct {
	ID     string `json:"id"`
	File   string `json:"file,omitempty"`
	Line   int    `json:"line,omitempty"`
	Detail string `json:"detail"`
}

// AreaReport is one area: whether it applies, who owns it, and its leads.
type AreaReport struct {
	Area     Area   `json:"area"`
	Relevant bool   `json:"relevant"`
	Selected bool   `json:"selected"`
	Why      string `json:"why"`
	// Owners are the team's dev agents that implement changes in this area;
	// Reviewers check them.
	Owners    []string `json:"owners"`
	Reviewers []string `json:"reviewers"`
	// Skills are installed skills that fit the area; Find names the topic
	// to search the web for when none is installed.
	Skills  []string `json:"skills"`
	Find    string   `json:"findSkill,omitempty"`
	Signals []Signal `json:"signals"`
	// More is how many signals were left out to keep the report short.
	More int `json:"moreSignals,omitempty"`
}

// Report is what the command reads before it plans.
type Report struct {
	Root   string          `json:"root"`
	Scope  []Area          `json:"scope"` // as requested; empty means every relevant area
	Stack  []string        `json:"stack"`
	Facets detect.Facets   `json:"facets"`
	Areas  []AreaReport    `json:"areas"`
	Team   []render.Member `json:"team"`
	// Checks are the project's verify commands (lint, typecheck, test), and
	// Builds the build commands SeniorKit can time.
	Checks []string `json:"checks"`
	Builds []string `json:"builds"`
	// ParallelAgents is how many analysis agents the computer can run at
	// once now, capped by the owners that have work.
	ParallelAgents int `json:"parallelAgents"`
	// CodeLines counts the lines of hand-written source (no tests, no
	// generated or vendored code); Small is true below SmallProject, where
	// one session analyzes faster and cheaper than briefing agents.
	CodeLines int         `json:"codeLines"`
	Small     bool        `json:"small"`
	LimitedBy string      `json:"limitedBy"`
	Baseline  *Saved      `json:"baseline,omitempty"`
	Notes     []string    `json:"notes,omitempty"`
	Machine   run.Machine `json:"machine"`
}

// Saved summarizes the stored baseline.
type Saved struct {
	Commit  string `json:"commit"`
	At      string `json:"at"`
	Metrics int    `json:"metrics"`
}

// SmallProject is the size, in lines of source code, below which the
// command analyzes in its own session instead of starting agents.
const SmallProject = 1000

// maxSignals bounds the leads per area: they are read into the model's
// context, and the agents find the rest when they look at the code.
const maxSignals = 12

// maxParallel bounds analysis agents however large the machine: more rarely
// finishes sooner and always spends more usage.
const maxParallel = 4

// agentOverhead is one read-only analysis agent: the checks and profilers it
// runs, with no dev server and no worktree.
var agentOverhead = run.Overhead{RAM: 1 << 30, CPU: 1}

// Analyze builds the report for root. It reads the project and the machine
// and writes nothing.
func Analyze(ctx context.Context, root string, scope []Area) (*Report, error) {
	plan, err := generate.Build(root, generate.Options{})
	if err != nil {
		return nil, err
	}
	idx, err := scan.Scan(plan.Root)
	if err != nil {
		return nil, err
	}
	det := plan.Detection
	r := &Report{Root: plan.Root, Scope: scope, Facets: det.Facets, Team: plan.Team}
	if r.Scope == nil {
		r.Scope = []Area{}
	}
	for _, p := range det.Packs {
		r.Stack = append(r.Stack, p.ID)
	}
	if len(det.Packs) == 0 {
		r.Notes = append(r.Notes, "no supported stack detected: there is no code to optimize yet")
	}

	skills := installedSkills(plan.Root)
	for _, a := range Areas {
		ar := AreaReport{Area: a, Owners: []string{}, Reviewers: []string{}, Skills: []string{}, Signals: []Signal{}}
		ar.Relevant, ar.Why = relevant(a, det, plan.Team, idx)
		ar.Selected = ar.Relevant && (len(scope) == 0 || slices.Contains(scope, a))
		if len(scope) > 0 && slices.Contains(scope, a) && !ar.Relevant {
			r.Notes = append(r.Notes, fmt.Sprintf("%s was asked for but does not apply: %s", a, ar.Why))
		}
		ar.Owners, ar.Reviewers = owners(a, plan.Team)
		ar.Skills = matchSkills(a, skills)
		if len(ar.Skills) == 0 && ar.Selected {
			ar.Find = findTopic(a, r.Stack)
		}
		if ar.Selected {
			sig := signals(a, idx)
			if len(sig) > maxSignals {
				ar.More = len(sig) - maxSignals
				sig = sig[:maxSignals]
			}
			ar.Signals = sig
		}
		r.Areas = append(r.Areas, ar)
	}

	if checks, err := hook.Resolve(plan.Root); err != nil {
		r.Notes = append(r.Notes, "project checks unavailable: "+err.Error())
	} else if checks == nil {
		r.Notes = append(r.Notes, "no .seniorkit/state.json: run `seniorkit init` so the checks can run")
	} else {
		for _, c := range checks.Verify {
			r.Checks = append(r.Checks, c.String())
		}
	}
	for _, b := range buildCommands(idx, workspaceDirs(plan)) {
		r.Builds = append(r.Builds, b.cmd.String())
	}
	if r.Checks == nil {
		r.Checks = []string{}
	}
	if r.Builds == nil {
		r.Builds = []string{}
	}

	r.CodeLines = codeLines(idx)
	r.Small = r.CodeLines < SmallProject
	r.Machine = run.SampleMachine(ctx, plan.Root)
	capa := run.LocalCap(r.Machine, 0, run.DefaultThresholds(r.Machine), agentOverhead)
	r.ParallelAgents, r.LimitedBy = min(max(capa.Agents, 1), maxParallel, max(busyOwners(r.Areas), 1)), capa.LimitedBy
	if capa.Critical {
		r.ParallelAgents = 1
		r.Notes = append(r.Notes, "the computer is short of memory: run one agent at a time")
	}
	if b, err := LoadBaseline(plan.Root); err == nil && b != nil {
		r.Baseline = &Saved{Commit: b.Commit, At: b.At.Format("2006-01-02 15:04"), Metrics: len(b.Metrics)}
	}
	return r, nil
}

// Selected returns the areas the command works on.
func (r *Report) Selected() []Area {
	var out []Area
	for _, a := range r.Areas {
		if a.Selected {
			out = append(out, a.Area)
		}
	}
	return out
}

// workspaceDirs are the directories that hold a package: the monorepo's
// workspaces, or the root.
func workspaceDirs(plan *generate.Plan) []string {
	var dirs []string
	for _, w := range plan.Detection.Workspaces {
		dirs = append(dirs, w.Dir)
	}
	if len(dirs) == 0 {
		dirs = []string{""}
	}
	return dirs
}

// busyOwners counts the distinct owners of the selected areas: each is one
// analysis agent at most.
func busyOwners(areas []AreaReport) int {
	seen := map[string]bool{}
	for _, a := range areas {
		if a.Selected {
			for _, o := range a.Owners {
				seen[o] = true
			}
		}
	}
	return len(seen)
}

// hasAny reports whether det has a value for one of the facets.
func hasAny(det *detect.Result, facets ...string) (string, bool) {
	for _, f := range facets {
		if v := det.Facets[f]; len(v) > 0 {
			return f + "=" + strings.Join(v, ","), true
		}
	}
	return "", false
}

func hasSide(team []render.Member, sides ...string) []string {
	var out []string
	for _, m := range team {
		if m.Kind == pack.AgentDev && slices.Contains(sides, m.Side) {
			out = append(out, m.Name+" ("+m.Stack+")")
		}
	}
	return out
}

// deployFiles are the files that describe how a project is built and run
// outside the developer's machine.
var deployFiles = []string{
	"**/Dockerfile", "**/Dockerfile.*", "**/*.Dockerfile", "**/docker-compose*.yml", "**/docker-compose*.yaml",
	"**/compose.yml", "**/compose.yaml", ".github/workflows/*.yml", ".github/workflows/*.yaml", ".gitlab-ci.yml",
	"Jenkinsfile", ".circleci/config.yml", "azure-pipelines.yml", "bitbucket-pipelines.yml", "**/fly.toml",
	"**/vercel.json", "**/netlify.toml", "**/render.yaml", "**/Procfile", "**/app.yaml", "**/serverless.yml",
	"**/Chart.yaml", "**/*.tf", "**/k8s/**/*.yaml", "**/kubernetes/**/*.yaml",
}

// manifests are dependency manifests, per ecosystem.
var manifests = []string{
	"**/package.json", "**/go.mod", "**/Cargo.toml", "**/pyproject.toml", "**/requirements*.txt", "**/Pipfile",
	"**/pom.xml", "**/build.gradle", "**/build.gradle.kts", "**/composer.json", "**/Gemfile", "**/*.csproj",
	"**/pubspec.yaml", "**/Package.swift", "**/mix.exs", "**/foundry.toml", "**/vcpkg.json", "**/conanfile.txt",
}

func globAny(idx *scan.FileIndex, patterns []string) []string {
	var out []string
	for _, p := range patterns {
		out = append(out, idx.Glob(p)...)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func firstFew(files []string) string {
	if len(files) > 3 {
		return strings.Join(files[:3], ", ") + fmt.Sprintf(" and %d more", len(files)-3)
	}
	return strings.Join(files, ", ")
}

// relevant decides from detection and files alone whether an area applies.
func relevant(a Area, det *detect.Result, team []render.Member, idx *scan.FileIndex) (bool, string) {
	code := len(det.Packs) > 0
	switch a {
	case Architecture, Performance:
		if !code {
			return false, "no code detected"
		}
		return true, "stack: " + packList(det)
	case Frontend:
		if s := hasSide(team, pack.RoleFrontend, pack.RoleMobile); len(s) > 0 {
			return true, strings.Join(s, "; ")
		}
		return false, "no frontend or mobile app detected"
	case Backend:
		if s := hasSide(team, pack.RoleBackend, pack.RoleSmartContract); len(s) > 0 {
			return true, strings.Join(s, "; ")
		}
		return false, "no backend, API, or contract detected"
	case Database:
		if why, ok := hasAny(det, "database", "orm", "db_access", "migrations"); ok {
			return true, why
		}
		if sql := idx.Glob("**/*.sql"); len(sql) > 0 {
			return true, "SQL files: " + firstFew(sql)
		}
		return false, "no database detected"
	case Build:
		if !code {
			return false, "no code detected"
		}
		if why, ok := hasAny(det, "build", "package_manager"); ok {
			return true, why
		}
		return true, "stack: " + packList(det)
	case Dependencies:
		if m := globAny(idx, manifests); len(m) > 0 {
			return true, firstFew(m)
		}
		return false, "no dependency manifest"
	case Deployment:
		if f := globAny(idx, deployFiles); len(f) > 0 {
			return true, firstFew(f)
		}
		if why, ok := hasAny(det, "deploy"); ok {
			return true, why
		}
		return false, "no Dockerfile, CI workflow, or deployment config"
	}
	return false, "unknown area"
}

func packList(det *detect.Result) string {
	ids := make([]string, len(det.Packs))
	for i, p := range det.Packs {
		ids[i] = p.ID
	}
	return strings.Join(ids, ", ")
}

// owners returns the dev agents that implement an area's changes and the
// agents that review them, by side.
func owners(a Area, team []render.Member) (devs, reviewers []string) {
	sides := map[Area][]string{
		Frontend: {pack.RoleFrontend, pack.RoleMobile},
		Backend:  {pack.RoleBackend, pack.RoleSmartContract},
		Database: {pack.RoleBackend},
	}[a]
	pick := func(kind string) []string {
		var out []string
		for _, m := range team {
			if m.Kind == kind && (sides == nil || slices.Contains(sides, m.Side)) {
				out = append(out, m.Name)
			}
		}
		return out
	}
	devs, reviewers = pick(pack.AgentDev), pick(pack.AgentReviewer)
	if len(devs) == 0 && sides != nil {
		// A project without that side (database in a CLI, say): the general
		// developer, or every dev agent, owns it.
		sides = nil
		devs, reviewers = pick(pack.AgentDev), pick(pack.AgentReviewer)
	}
	if a == Deployment || a == Dependencies {
		for _, m := range team {
			if m.Kind == pack.AgentSecurity {
				reviewers = append(reviewers, m.Name)
			}
		}
	}
	if devs == nil {
		devs = []string{}
	}
	if reviewers == nil {
		reviewers = []string{}
	}
	return devs, reviewers
}

// skillWords match an installed skill's folder name to an area.
var skillWords = map[Area][]string{
	Architecture: {"architecture", "design-patterns", "refactor", "project-layout", "feature-slicing", "composition", "clean-code"},
	Performance:  {"perf", "benchmark", "profil", "optimiz", "memory", "web-vitals"},
	Frontend:     {"react-best-practices", "frontend-perf", "web-vitals", "bundle", "next", "vue", "angular", "svelte", "lighthouse"},
	Backend:      {"http-api", "concurrency", "context", "grpc", "distributed", "backend", "api-design", "caching"},
	Database:     {"database", "sql", "postgres", "mysql", "query", "orm", "prisma", "migration"},
	Build:        {"build", "bundle", "lint", "compil", "monorepo", "vite", "webpack", "turbo"},
	Dependencies: {"dependency", "dependencies", "supply-chain"},
	Deployment:   {"delivery", "docker", "deploy", "ci", "kubernetes", "container", "github-actions", "terraform", "cloud"},
}

// installedSkills lists the skills in the project's skill folders (Claude
// Code and Codex).
func installedSkills(root string) []string {
	var out []string
	for _, dir := range []string{".claude/skills", ".agents/skills"} {
		found, _ := filepath.Glob(filepath.Join(root, filepath.FromSlash(dir), "*", "SKILL.md"))
		for _, f := range found {
			out = append(out, filepath.Base(filepath.Dir(f)))
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func matchSkills(a Area, installed []string) []string {
	out := []string{}
	for _, s := range installed {
		for _, w := range skillWords[a] {
			if wordIn(s, w) {
				out = append(out, s)
				break
			}
		}
	}
	return out
}

// wordIn matches w at a word start in a dash-separated skill name, so "ci"
// matches "github-ci" but not "concurrency".
func wordIn(name, w string) bool {
	for i := 0; i+len(w) <= len(name); i++ {
		if (i == 0 || name[i-1] == '-') && strings.HasPrefix(name[i:], w) {
			return true
		}
	}
	return false
}

// findTopic is what /seniorkit:skills searches for when an area has no
// fitting skill installed.
func findTopic(a Area, stack []string) string {
	lang := strings.Join(stack, " ")
	switch a {
	case Architecture:
		return lang + " architecture and refactoring"
	case Performance:
		return lang + " performance profiling and benchmarking"
	case Frontend:
		return "frontend performance (bundle size, rendering, Core Web Vitals)"
	case Backend:
		return lang + " backend performance (latency, concurrency, caching)"
	case Database:
		return "database query and index optimization"
	case Build:
		return lang + " build and bundle optimization"
	case Dependencies:
		return lang + " dependency auditing"
	case Deployment:
		return "Docker image and CI/CD optimization"
	}
	return ""
}

// readText reads a small text file through the index, or returns "".
func readText(idx *scan.FileIndex, p string) string {
	data, err := idx.Read(p, 256<<10)
	if err != nil {
		return ""
	}
	return string(data)
}

func dirOf(p string) string {
	if d := path.Dir(p); d != "." {
		return d
	}
	return ""
}
