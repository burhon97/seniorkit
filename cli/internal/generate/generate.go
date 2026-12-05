// Package generate builds the plan behind `seniorkit init` and `update`:
// scan, detect, select rules, render, and merge into the existing files.
// Building a plan never writes; Apply does, file by file.
package generate

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/burhon97/seniorkit/cli/internal/detect"
	"github.com/burhon97/seniorkit/cli/internal/fsx"
	"github.com/burhon97/seniorkit/cli/internal/host"
	"github.com/burhon97/seniorkit/cli/internal/merge"
	"github.com/burhon97/seniorkit/cli/internal/model"
	"github.com/burhon97/seniorkit/cli/internal/pack"
	"github.com/burhon97/seniorkit/cli/internal/render"
	"github.com/burhon97/seniorkit/cli/internal/scan"
	"github.com/burhon97/seniorkit/cli/internal/settings"
	"github.com/burhon97/seniorkit/cli/internal/state"
)

// Status summarizes what will happen to one file.
type Status string

// File statuses.
const (
	StatusCreate    Status = "create"
	StatusUpdate    Status = "update"
	StatusDelete    Status = "delete"
	StatusUnchanged Status = "unchanged"
	StatusSkipped   Status = "skipped"
)

// WholeFileID is the change id reported for files SeniorKit generates whole.
const WholeFileID = "file"

// FilePlan is the planned change to one managed file.
type FilePlan struct {
	Path    string // relative to the root, slash-separated
	Status  Status
	Reason  string // set when skipped
	Before  []byte // nil when the file does not exist
	After   []byte // nil when the file is deleted
	Changes []merge.Change
	// Skill names the fallback skill this file belongs to, if any: a skill
	// is many files, shown and approved as one.
	Skill string

	root string
	mode fs.FileMode
	// next is the state entry after this file is applied; nil removes it.
	next *state.FileInfo
	// track is false for files outside the state file (the git hook).
	track bool
	// keep leaves the state entry alone (conflicts, deletions the user made).
	keep bool
}

// Pending reports whether applying the plan would write this file.
func (f FilePlan) Pending() bool {
	return f.Status == StatusCreate || f.Status == StatusUpdate || f.Status == StatusDelete
}

// Plan is the full set of planned changes.
type Plan struct {
	Root      string
	Detection *detect.Result
	Files     []FilePlan
	// Previous is what the last run detected (nil before the first run).
	Previous *Snapshot
	// RulesAdded and RulesRemoved compare the CLAUDE.md rules with Previous.
	RulesAdded, RulesRemoved []string
	// Hosts are the AI tools this plan sets up (host.Claude, host.Codex),
	// and HostsWhy says how they were chosen.
	Hosts    []string
	HostsWhy string
	// Team is the agents the project needs. SeniorKit writes none of them:
	// /seniorkit:init finds each one and its skills on the web.
	Team []render.Member
	// Bundled lists SeniorKit's fallback skills that fit this project, and
	// which of them the user chose to install.
	Bundled []BundledSkill
	// Skills are each team member's installed skills, as its agent lists them.
	Skills map[string]render.AgentSkills
	state  *state.State
	// released reports that the state changed without any file changing
	// (agents and skills an earlier version generated were dropped, or the
	// hosts changed), so the state must be saved.
	released bool
}

// Snapshot is a past detection result from the state file.
type Snapshot struct {
	Packs  []detect.PackRef
	Facets detect.Facets
}

// Options tunes plan building.
type Options struct {
	// Reset maps a file path to block ids whose hand edits may be
	// overwritten. For whole files, the id is WholeFileID.
	Reset map[string][]string
	// Bundled is --bundled-skills: which of SeniorKit's fallback skills to
	// install ("all", "none", or names separated by commas); empty keeps the
	// project's saved choice.
	Bundled string
	// ToolVersion is recorded in the state file.
	ToolVersion string
	// GitHooks installs the git pre-commit hook. An installed SeniorKit hook
	// is kept current either way.
	GitHooks bool
	// RestoreMissing re-creates generated files that are missing on disk even
	// though the state file says SeniorKit wrote them (`init`). Without it a
	// missing file counts as deleted by the user and stays deleted (`update`),
	// unless the whole .claude/ directory is gone.
	RestoreMissing bool
	// Hosts forces the AI tools to set up (--agent); nil decides from
	// Running, the project, and Installed. HostsFrom names where they came from.
	Hosts     []string
	HostsFrom string
	// Running is the tool SeniorKit runs in ("" from a plain terminal), and
	// RunningWhy how that was detected.
	Running, RunningWhy string
	// Installed lists the tools on PATH, for a new project set up from a
	// plain terminal.
	Installed []string
}

// chooseHosts decides which AI tools to set up: the ones forced, else the
// ones the project already has plus the one SeniorKit runs in, else the
// tool folders in the project, else the installed tools, else Claude Code.
func chooseHosts(root string, st *state.State, initialized bool, opts Options) ([]string, string) {
	if len(opts.Hosts) > 0 {
		return host.Sorted(opts.Hosts), "chosen with " + cmp.Or(opts.HostsFrom, "--agent")
	}
	prev := st.Hosts
	if len(prev) == 0 && initialized {
		prev = []string{host.Claude} // set up before Codex support
	}
	if opts.Running != "" {
		why := opts.RunningWhy
		if len(prev) > 0 && !slices.Contains(prev, opts.Running) {
			why += "; the project was already set up for " + names(prev)
		}
		return host.Sorted(append(slices.Clone(prev), opts.Running)), why
	}
	if len(prev) > 0 {
		return host.Sorted(prev), "the project is set up for " + names(prev)
	}
	var found []string
	if isDir(root, ".claude") {
		found = append(found, host.Claude)
	}
	if isDir(root, ".codex") || isDir(root, ".agents") {
		found = append(found, host.Codex)
	}
	if len(found) > 0 {
		return host.Sorted(found), "the project has a folder for " + names(found)
	}
	if len(opts.Installed) > 0 {
		return host.Sorted(opts.Installed), names(opts.Installed) + " installed"
	}
	return []string{host.Claude}, "neither Claude Code nor Codex found; the default"
}

func names(hs []string) string {
	out := make([]string, 0, len(hs))
	for _, h := range host.Sorted(hs) {
		out = append(out, host.Name(h))
	}
	return strings.Join(out, " and ")
}

func isDir(root, rel string) bool {
	info, err := os.Stat(filepath.Join(root, rel))
	return err == nil && info.IsDir()
}

// Pending reports whether any file would be written.
func (p *Plan) Pending() bool {
	return slices.ContainsFunc(p.Files, FilePlan.Pending)
}

// Build scans root and plans every managed file. It does not write.
func Build(root string, opts Options) (*Plan, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	packs, err := pack.LoadAll(pack.Embedded())
	if err != nil {
		return nil, fmt.Errorf("load packs: %w", err)
	}
	m, err := model.New(packs)
	if err != nil {
		return nil, fmt.Errorf("build rule model: %w", err)
	}
	assets, err := model.NewAssets(packs)
	if err != nil {
		return nil, fmt.Errorf("build pack assets: %w", err)
	}
	idx, err := scan.Scan(abs)
	if err != nil {
		return nil, err
	}
	det, err := detect.Detect(idx, packs)
	if err != nil {
		return nil, err
	}
	st, err := state.Load(abs)
	if err != nil {
		return nil, err
	}
	forgetMissing(abs, st, opts.RestoreMissing)

	plan := &Plan{Root: abs, Detection: det, state: st}
	if len(st.Packs) > 0 {
		plan.Previous = &Snapshot{Packs: st.Packs, Facets: st.Facets}
	}
	plan.Hosts, plan.HostsWhy = chooseHosts(abs, st, plan.Previous != nil, opts)
	hasHost := func(h string) bool { return slices.Contains(plan.Hosts, h) }
	if len(det.Packs) == 0 {
		return plan, nil
	}

	applied := make([]string, len(det.Packs))
	for i, p := range det.Packs {
		applied[i] = p.ID
	}
	data := model.Data{Facets: det.Facets}
	if gm := idx.Manifests.GoMod; gm != nil {
		data.GoVersion = gm.GoVersion
	}
	for _, w := range det.Workspaces {
		if data.GoVersion == "" {
			data.GoVersion = w.GoVersion
		}
	}
	workspaces := func(target string) []render.Workspace {
		out := make([]render.Workspace, 0, len(det.Workspaces))
		for _, w := range det.Workspaces {
			out = append(out, render.Workspace{
				Dir:   w.Dir,
				Rules: m.Select(w.Packs, w.Facets, target),
				Data:  model.Data{Facets: w.Facets, GoVersion: w.GoVersion},
			})
		}
		return out
	}
	docs := userDocs{
		business: regularFile(abs, render.BusinessPath),
		plan:     regularFile(abs, render.PlanPath),
		deploy:   regularFile(abs, render.DeployPath),
	}
	if plan.Previous != nil {
		plan.RulesAdded, plan.RulesRemoved = ruleDelta(m, plan.Previous, applied, det.Facets)
	}

	for _, t := range render.Targets {
		if t.Name == model.TargetClaude && !hasHost(host.Claude) {
			continue
		}
		fp, err := planMarkdown(abs, t, m.Select(applied, det.Facets, t.Name), data, workspaces(t.Name), docs, st, opts)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", t.File, err)
		}
		plan.Files = append(plan.Files, fp)
	}

	for _, h := range []struct {
		host, path string
		groups     []settings.Group
	}{{host.Claude, settings.Path, settings.Desired()}, {host.Codex, settings.CodexPath, settings.DesiredCodex()}} {
		if !hasHost(h.host) {
			// A tool the project was set up for and no longer is (--agent):
			// take SeniorKit's hooks out of its settings, keep the rest. The
			// settings file's state entry, not the host list, says hooks may
			// be there: it is dropped only once they are removed, so a removal
			// the user declined is offered again on the next run.
			if _, wrote := st.Files[h.path]; wrote || slices.Contains(st.Hosts, h.host) {
				fp, err := planSettingsRemoval(abs, h.path)
				if err != nil {
					return nil, err
				}
				if fp.Status != StatusUnchanged {
					plan.Files = append(plan.Files, fp)
				} else {
					delete(st.Files, h.path) // nothing of SeniorKit's is left there
				}
			}
			continue
		}
		fp, err := planSettings(abs, h.path, h.groups, st, opts)
		if err != nil {
			return nil, err
		}
		plan.Files = append(plan.Files, fp)
	}

	whole, sides := projectSides(assets, packs, det)
	plan.Team = render.Team(whole, sides, assets.Runs(applied, det.Facets))
	// SeniorKit's built-in agents are the team's fallback; /seniorkit:skills
	// may replace them with better ones from the web.
	fits := assets.Skills(applied, det.Facets)
	selection, err := selectBundled(st.BundledSkills, opts.Bundled, fits)
	if err != nil {
		return nil, err
	}
	if !slices.Equal(selection, st.BundledSkills) {
		plan.released = true // the choice is saved even when no file changes
	}
	st.BundledSkills = selection
	plan.Bundled = bundledFor(plan.Team, fits, selection)
	wanted := map[string]bool{}
	additions, err := agentAdditions(abs, plan.Team)
	if err != nil {
		return nil, err
	}
	for _, h := range plan.Hosts {
		rh := render.Claude
		if h == host.Codex {
			rh = render.Codex
		}
		own, err := teamSkills(abs, rh)
		if err != nil {
			return nil, err
		}
		installed, err := plan.planSkills(abs, rh, wanted, st, opts)
		if err != nil {
			return nil, err
		}
		plan.Skills = memberSkills(plan.Team, plan.Bundled, installed, own)
		agents, err := render.AgentsWith(plan.Team, rh, docs.business, plan.Skills, additions)
		if err != nil {
			return nil, err
		}
		for i, f := range agents {
			wanted[f.Path] = true
			fp, owner, err := plan.planAgent(abs, f.Path, f.Content, st, opts)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", f.Path, err)
			}
			plan.Files = append(plan.Files, fp)
			if plan.Team[i].Agent == "" {
				plan.Team[i].Agent = owner
			}
		}
	}
	for _, p := range slices.Sorted(maps.Keys(st.Files)) {
		switch {
		case (strings.HasPrefix(p, ".claude/agents/") || strings.HasPrefix(p, ".codex/agents/") ||
			strings.HasPrefix(p, ".claude/skills/") || strings.HasPrefix(p, ".agents/skills/")) && !wanted[p]:
			// A built-in agent the team no longer needs (a side went away,
			// or a tool was dropped), or a fallback skill no longer chosen
			// (a better one came from the web): removed unless the user
			// changed it.
			fp, _, err := plan.planAgent(abs, p, nil, st, opts)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", p, err)
			}
			for _, dir := range []string{render.Claude.SkillDir + "/", render.Codex.SkillDir + "/"} {
				if rest, ok := strings.CutPrefix(p, dir); ok {
					fp.Skill, _, _ = strings.Cut(rest, "/") // shown as one skill, not file by file
				}
			}
			plan.Files = append(plan.Files, fp)
		}
	}

	if fp, ok := planGitHook(abs, opts.GitHooks); ok {
		plan.Files = append(plan.Files, fp)
	}

	st.ToolVersion = opts.ToolVersion
	st.Packs = det.Packs
	st.Facets = det.Facets
	st.Workspaces = det.Workspaces
	if !slices.Equal(st.Hosts, plan.Hosts) {
		plan.released = true // a new host choice is saved even when no file changes
	}
	st.Hosts = plan.Hosts
	if err := plan.checkResets(opts.Reset); err != nil {
		return nil, err
	}
	return plan, nil
}

// checkResets rejects a --reset-block that names nothing SeniorKit manages
// here, so a typo is not answered with "Up to date".
func (p *Plan) checkResets(resets map[string][]string) error {
	for _, file := range slices.Sorted(maps.Keys(resets)) {
		i := slices.IndexFunc(p.Files, func(f FilePlan) bool { return f.Path == file })
		if i < 0 {
			var managed []string
			for _, f := range p.Files {
				managed = append(managed, f.Path)
			}
			return fmt.Errorf("--reset-block %s: SeniorKit does not manage that file here; it manages %s", file, strings.Join(managed, ", "))
		}
		whole := !slices.ContainsFunc(render.Targets, func(t render.Target) bool { return t.File == file })
		for _, block := range resets[file] {
			if whole && block == WholeFileID {
				continue
			}
			if whole {
				return fmt.Errorf("--reset-block %s:%s: %s is generated whole; use --reset-block %s", file, block, file, file)
			}
			if !slices.ContainsFunc(p.Files[i].Changes, func(c merge.Change) bool { return c.ID == block }) {
				var ids []string
				for _, c := range p.Files[i].Changes {
					ids = append(ids, c.ID)
				}
				return fmt.Errorf("--reset-block %s:%s: %s has no block %q; its blocks are %s", file, block, file, block, strings.Join(ids, ", "))
			}
		}
	}
	return nil
}

// regularFile reports whether rel names a regular file under root.
func regularFile(root, rel string) bool {
	info, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel)))
	return err == nil && info.Mode().IsRegular()
}

// projectSides splits the project into its sides. In a monorepo a side covers
// the packages that provide it: its agents work in that stack and those folders.
func projectSides(assets *model.Assets, packs []*pack.Pack, det *detect.Result) (render.Side, []render.Side) {
	applied := make([]string, len(det.Packs))
	for i, p := range det.Packs {
		applied[i] = p.ID
	}
	stack := func(ids []string, facets map[string][]string) string {
		names := make([]string, 0, len(ids))
		for _, id := range ids {
			names = append(names, stackLabel(packs, id, facets))
		}
		return strings.Join(names, " and ")
	}
	whole := render.Side{Stack: stack(applied, det.Facets)}
	var sides []render.Side
	for _, role := range assets.Roles(applied, det.Facets) {
		side := render.Side{Role: role}
		var ids []string
		facets := map[string][]string{}
		for _, w := range det.Workspaces {
			if !slices.Contains(assets.Roles(w.Packs, w.Facets), role) {
				continue
			}
			if w.Dir != "" {
				side.Dirs = append(side.Dirs, w.Dir)
			}
			for _, id := range w.Packs {
				// Only the packs that provide this side name its stack (not an add-on's scripts).
				if !slices.Contains(ids, id) && slices.Contains(assets.Roles([]string{id}, w.Facets), role) {
					ids = append(ids, id)
				}
			}
			for f, vs := range w.Facets {
				for _, v := range vs {
					if !slices.Contains(facets[f], v) {
						facets[f] = append(facets[f], v)
					}
				}
			}
		}
		if len(det.Workspaces) == 0 {
			for _, id := range applied {
				if slices.Contains(assets.Roles([]string{id}, det.Facets), role) {
					ids = append(ids, id)
				}
			}
			facets = det.Facets
		}
		side.Stack = stack(ids, facets)
		sides = append(sides, side)
	}
	return whole, sides
}

// toolDirs hold the files SeniorKit generates for each AI tool.
var toolDirs = []string{".claude", ".codex", ".agents"}

// forgetMissing reconciles the state file with the disk: it drops the
// entries of generated files that no longer exist, so they are re-created
// instead of being kept deleted. With all false it does so only when a
// whole tool directory (.claude/, .codex/, .agents/) is gone, which is a
// reset, not a choice about one file; a single deleted file stays deleted.
// A file removed with `seniorkit agent remove` (FileInfo.Removed) is never
// forgotten: only --reset-block brings it back.
func forgetMissing(root string, st *state.State, all bool) {
	gone := map[string]bool{}
	for _, d := range toolDirs {
		_, err := os.Stat(filepath.Join(root, d))
		gone[d] = errors.Is(err, fs.ErrNotExist)
	}
	for p, info := range st.Files {
		dir, _, _ := strings.Cut(p, "/")
		if reset := all || gone[dir]; !reset || info.Removed {
			continue
		}
		if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(p))); errors.Is(err, fs.ErrNotExist) {
			delete(st.Files, p)
		}
	}
}

// frameworkFacets are the facets whose values name a project's frameworks.
var frameworkFacets = []string{"framework", "router"}

// frameworkNames spells facet values the way their projects do.
var frameworkNames = map[string]string{
	// Languages of the generic pack.
	"ruby": "Ruby", "elixir": "Elixir", "erlang": "Erlang", "gleam": "Gleam", "scala": "Scala", "haskell": "Haskell",
	"ocaml": "OCaml", "fsharp": "F#", "clojure": "Clojure", "lua": "Lua", "perl": "Perl", "r": "R", "julia": "Julia",
	"zig": "Zig", "nim": "Nim", "crystal": "Crystal", "elm": "Elm", "fortran": "Fortran", "terraform": "Terraform",
	"rails": "Rails", "phoenix": "Phoenix",
	"next": "Next.js", "react": "React", "vite": "Vite", "vue": "Vue", "nuxt": "Nuxt", "angular": "Angular", "svelte": "Svelte", "sveltekit": "SvelteKit", "nestjs": "NestJS", "laravel": "Laravel", "symfony": "Symfony", "slim": "Slim", "wordpress": "WordPress", "ktor": "Ktor", "android": "Android", "kmp": "Kotlin Multiplatform", "vapor": "Vapor", "hummingbird": "Hummingbird", "apple-app": "Apple app", "flutter": "Flutter", "dart_frog": "Dart Frog", "shelf": "Shelf", "serverpod": "Serverpod", "dbt": "dbt", "foundry": "Foundry", "hardhat": "Hardhat", "truffle": "Truffle", "ape": "Ape", "express": "Express", "fastify": "Fastify",
	"django": "Django", "fastapi": "FastAPI", "flask": "Flask",
	"spring-boot": "Spring Boot", "quarkus": "Quarkus", "micronaut": "Micronaut",
	"qt": "Qt", "aspnetcore": "ASP.NET Core", "blazor": "Blazor", "worker": "Worker Service",
	"azure-functions": "Azure Functions", "aspire": "Aspire", "maui": ".NET MAUI", "wpf": "WPF", "winforms": "Windows Forms",
	"axum": "axum", "actix-web": "Actix Web", "rocket": "Rocket", "warp": "warp", "poem": "Poem", "loco": "Loco",
	"tonic": "tonic", "tauri": "Tauri", "leptos": "Leptos", "dioxus": "Dioxus", "yew": "Yew", "bevy": "Bevy", "chi": "chi", "gin": "Gin", "echo": "Echo", "fiber": "Fiber", "net-http": "net/http",
}

// stackLabel names a pack's stack by the frameworks actually detected, e.g.
// "TypeScript (React, Vite)" rather than the pack's catch-all display name.
// Only values the pack itself declares count, so a monorepo's Python
// frameworks never show up in its TypeScript label.
func stackLabel(packs []*pack.Pack, id string, facets map[string][]string) string {
	i := slices.IndexFunc(packs, func(p *pack.Pack) bool { return p.ID == id })
	if i < 0 {
		return id
	}
	p := packs[i]
	base, _, _ := strings.Cut(p.Name, " (")
	if p.Addon {
		// An add-on that names languages (the generic pack) is labeled by the ones detected.
		if langs := declaredNames(p, "language", facets); len(langs) > 0 {
			base = strings.Join(langs, ", ")
		}
	}
	var found []string
	for _, f := range frameworkFacets {
		for _, v := range facets[f] {
			declared := slices.ContainsFunc(p.Detect.Facets, func(r pack.FacetRule) bool { return r.Facet == f && r.Value == v })
			if !declared {
				continue
			}
			name := frameworkNames[v]
			if name == "" {
				name = v
			}
			if !slices.Contains(found, name) {
				found = append(found, name)
			}
		}
	}
	if len(found) == 0 {
		return base
	}
	return base + " (" + strings.Join(found, ", ") + ")"
}

// declaredNames spells the detected values of facet that pack p itself
// declares, in detection order.
func declaredNames(p *pack.Pack, facet string, facets map[string][]string) []string {
	var out []string
	for _, v := range facets[facet] {
		if !slices.ContainsFunc(p.Detect.Facets, func(r pack.FacetRule) bool { return r.Facet == facet && r.Value == v }) {
			continue
		}
		name := frameworkNames[v]
		if name == "" {
			name = v
		}
		out = append(out, name)
	}
	return out
}

// FacetDelta lists "facet=value" pairs gained and lost since the last run.
func (p *Plan) FacetDelta() (added, removed []string) {
	if p.Previous == nil {
		return nil, nil
	}
	pairs := func(f detect.Facets) []string {
		var out []string
		for _, k := range slices.Sorted(maps.Keys(f)) {
			for _, v := range f[k] {
				out = append(out, k+"="+v)
			}
		}
		return out
	}
	before, after := pairs(p.Previous.Facets), pairs(p.Detection.Facets)
	for _, f := range after {
		if !slices.Contains(before, f) {
			added = append(added, f)
		}
	}
	for _, f := range before {
		if !slices.Contains(after, f) {
			removed = append(removed, f)
		}
	}
	return added, removed
}

// ruleDelta lists CLAUDE.md rule ids gained and lost since prev.
func ruleDelta(m *model.Model, prev *Snapshot, applied []string, facets detect.Facets) (added, removed []string) {
	ids := func(packs []string, f detect.Facets) []string {
		var out []string
		for _, r := range m.Select(packs, f, model.TargetClaude) {
			out = append(out, r.ID)
		}
		return out
	}
	var prevPacks []string
	for _, p := range prev.Packs {
		prevPacks = append(prevPacks, p.ID)
	}
	before, after := ids(prevPacks, prev.Facets), ids(applied, facets)
	for _, id := range after {
		if !slices.Contains(before, id) {
			added = append(added, id)
		}
	}
	for _, id := range before {
		if !slices.Contains(after, id) {
			removed = append(removed, id)
		}
	}
	return added, removed
}

// readTarget reads a managed file, refusing symlinks: writing via rename
// would replace the link (e.g. CLAUDE.md -> AGENTS.md) with a regular file,
// and a linked folder (.claude -> elsewhere) would take the write out of
// the project. existing is nil when the file does not exist.
func readTarget(root, rel string) (existing []byte, skip string, err error) {
	link, err := fsx.IsSymlinkIn(root, rel)
	if err == nil && !link {
		existing, err = fsx.ReadFileIn(root, rel)
	}
	switch {
	case link:
		return nil, "is a symlink; edit its target instead", nil
	case errors.Is(err, fs.ErrNotExist):
		return nil, "", nil
	case err != nil:
		if dir := fsx.SymlinkedParent(root, rel); dir != "" {
			return nil, dir + " is a symlink that leaves the project; SeniorKit only writes inside it", nil
		}
		return nil, "", err
	case existing == nil:
		return []byte{}, "", nil // exists but empty: merge, don't create
	}
	return existing, "", nil
}

func newPlan(root, rel string) FilePlan {
	return FilePlan{Path: rel, root: root, mode: 0o644, track: true}
}

func (fp *FilePlan) setStatus(existing, after []byte) {
	fp.Before, fp.After = existing, after
	switch {
	case existing == nil && after != nil:
		fp.Status = StatusCreate
	case existing != nil && after == nil:
		fp.Status = StatusDelete
	case string(existing) != string(after):
		fp.Status = StatusUpdate
	default:
		fp.Status = StatusUnchanged
	}
}

// userDocs records which user-owned documents exist; each one gets a managed
// block in CLAUDE.md and AGENTS.md that points to it.
type userDocs struct{ business, plan, deploy bool }

func planMarkdown(root string, t render.Target, rules []*model.Rule, data model.Data, workspaces []render.Workspace, docs userDocs,
	st *state.State, opts Options) (FilePlan, error) {
	fp := newPlan(root, t.File)
	existing, skip, err := readTarget(fp.root, fp.Path)
	if err != nil || skip != "" {
		fp.Status, fp.Reason = StatusSkipped, skip
		return fp, err
	}
	blocks, err := render.Blocks(t, rules, data, workspaces)
	if err != nil {
		return fp, err
	}
	// After the intro and communication: the product, its plan, and where it
	// runs come before the stack.
	at := 2
	for _, b := range []struct {
		ok    bool
		block render.Block
	}{{docs.business, render.BusinessBlock(t)}, {docs.plan, render.PlanBlock(t)}, {docs.deploy, render.DeployBlock()}} {
		if b.ok {
			blocks = slices.Insert(blocks, at, b.block)
			at++
		}
	}
	res, err := merge.Merge(existing, blocks, merge.Options{
		Written: st.Files[t.File].Blocks,
		Reset:   opts.Reset[t.File],
	})
	if err != nil {
		return fp, err
	}
	fp.setStatus(existing, res.Content)
	fp.Changes = res.Changes
	fp.next = &state.FileInfo{Blocks: owned(res.Changes)}
	return fp, nil
}

func planSettings(root, path string, groups []settings.Group, st *state.State, opts Options) (FilePlan, error) {
	fp := newPlan(root, path)
	existing, skip, err := readTarget(fp.root, fp.Path)
	if err != nil || skip != "" {
		fp.Status, fp.Reason = StatusSkipped, skip
		return fp, err
	}
	// The state lists the hooks written before as "hook:<command>", next to
	// the BlockID that says the file was written at all.
	var previous []string
	for _, b := range st.Files[path].Blocks {
		if cmd, ok := strings.CutPrefix(b, hookPrefix); ok {
			previous = append(previous, cmd)
		}
	}
	written := slices.Contains(st.Files[path].Blocks, settings.BlockID)
	if slices.Contains(opts.Reset[path], WholeFileID) {
		written, previous = false, nil // --reset-block FILE: put every hook back
	}
	after, action, err := settings.Merge(existing, groups, settings.Options{Written: written, Previous: previous, File: path})
	if err != nil {
		return fp, err
	}
	fp.setStatus(existing, after)
	fp.Changes = []merge.Change{{ID: settings.BlockID, Action: action}}
	if action == merge.KeptDeleted {
		fp.keep = true
	} else {
		blocks := []string{settings.BlockID}
		for _, cmd := range settings.Commands(groups) {
			blocks = append(blocks, hookPrefix+cmd)
		}
		fp.next = &state.FileInfo{Blocks: blocks}
	}
	return fp, nil
}

// hookPrefix marks a hook command in a settings file's state entry.
const hookPrefix = "hook:"

// planSettingsRemoval plans taking SeniorKit's hooks out of a settings file
// for a tool the project no longer uses: the file is deleted only when
// nothing else is left in it, and its state entry is dropped.
func planSettingsRemoval(root, path string) (FilePlan, error) {
	fp := newPlan(root, path)
	existing, skip, err := readTarget(fp.root, fp.Path)
	if err != nil || skip != "" {
		fp.Status, fp.Reason, fp.keep = StatusSkipped, skip, true
		return fp, err
	}
	if existing == nil {
		fp.Status = StatusUnchanged
		return fp, nil
	}
	after, unchanged, err := settings.Remove(existing, path)
	if err != nil {
		return fp, err
	}
	if unchanged {
		fp.Status, fp.keep = StatusUnchanged, true
		return fp, nil
	}
	fp.setStatus(existing, after)
	fp.Changes = []merge.Change{{ID: settings.BlockID, Action: merge.Remove}}
	return fp, nil
}

// planWhole plans a file SeniorKit generates whole. want is nil when the
// file is no longer selected. A file the user edited is never overwritten
// or deleted without --reset-block FILE (or FILE:file).
func planWhole(root, rel string, want []byte, st *state.State, opts Options) (FilePlan, error) {
	fp := newPlan(root, rel)
	existing, skip, err := readTarget(fp.root, fp.Path)
	if err != nil || skip != "" {
		fp.Status, fp.Reason, fp.keep = StatusSkipped, skip, true
		return fp, err
	}
	written := st.Files[rel].Hash
	edited := existing != nil && render.Hash(string(existing)) != written
	reset := slices.Contains(opts.Reset[rel], WholeFileID)
	change := func(a merge.Action) { fp.Changes = []merge.Change{{ID: WholeFileID, Action: a}} }

	switch {
	case want == nil && existing == nil:
		fp.Status, fp.next = StatusUnchanged, nil // stale state entry
	case want == nil && edited && !reset:
		fp.Before, fp.After, fp.Status, fp.keep = existing, existing, StatusUnchanged, true
		change(merge.Conflict)
	case want == nil:
		fp.setStatus(existing, nil)
		change(merge.Remove)
	case existing == nil && written != "" && !reset:
		fp.Status, fp.keep = StatusUnchanged, true
		change(merge.KeptDeleted)
	case existing == nil:
		fp.setStatus(nil, want)
		change(merge.Create)
	case string(existing) == string(want):
		fp.setStatus(existing, want)
		fp.next = &state.FileInfo{Hash: render.Hash(string(want))}
		change(merge.Unchanged)
	case (written != "" && !edited) || reset:
		fp.setStatus(existing, want)
		fp.next = &state.FileInfo{Hash: render.Hash(string(want))}
		change(merge.Update)
	default: // the user's own file, or our file edited by hand
		fp.Before, fp.After, fp.Status, fp.keep = existing, existing, StatusUnchanged, true
		change(merge.Conflict)
	}
	if fp.Status == StatusCreate {
		fp.next = &state.FileInfo{Hash: render.Hash(string(want))}
	}
	return fp, nil
}

// planAgent plans a built-in agent file (want nil: no longer needed). An
// agent the user edited, replaced (for example with one from the web), or
// wrote themselves is theirs: it is kept, released from the state so later
// runs leave it alone silently, and reported as render.AgentOwn. One the
// user deleted stays deleted (render.AgentNone).
func (plan *Plan) planAgent(root, rel string, want []byte, st *state.State, opts Options) (FilePlan, string, error) {
	fp, err := planWhole(root, rel, want, st, opts)
	if err != nil || len(fp.Changes) == 0 {
		return fp, render.AgentOwn, err
	}
	switch fp.Changes[0].Action {
	case merge.Conflict:
		fp.Changes[0].Action = merge.Unchanged
		fp.Reason = "yours, left alone"
		if _, tracked := st.Files[rel]; tracked {
			fp.keep, fp.next = false, nil
			plan.released = true
		}
		return fp, render.AgentOwn, nil
	case merge.KeptDeleted:
		return fp, render.AgentNone, nil
	}
	return fp, render.AgentBuiltin, nil
}

// planGitHook plans .git/hooks/pre-commit. ok is false when there is
// nothing to report (no flag and no SeniorKit hook installed).
func planGitHook(root string, install bool) (FilePlan, bool) {
	fp := newPlan(root, render.GitHookPath)
	fp.mode, fp.track, fp.keep = 0o755, false, true
	skip := func(reason string) (FilePlan, bool) {
		fp.Status, fp.Reason = StatusSkipped, reason
		return fp, install
	}
	gitDir := filepath.Join(root, ".git")
	if info, err := os.Stat(gitDir); err != nil || !info.IsDir() {
		return skip("not the root of a git repository (worktrees and submodules are not supported yet)")
	}
	if hooksPath := gitConfig(root, "core.hookspath"); hooksPath != "" {
		return skip(fmt.Sprintf("core.hooksPath is %q (a hook manager such as husky?); add `seniorkit hook git-pre-commit` to its pre-commit hook", hooksPath))
	}
	existing, reason, err := readTarget(fp.root, fp.Path)
	if err != nil {
		return skip(err.Error())
	}
	if reason != "" {
		return skip(reason)
	}
	ours := existing != nil && strings.Contains(string(existing), render.GitHookMarker)
	switch {
	case existing != nil && !ours:
		return skip("a pre-commit hook that SeniorKit did not write exists; add `seniorkit hook git-pre-commit` to it")
	case !install && !ours:
		return fp, false
	}
	fp.setStatus(existing, []byte(render.GitHook))
	return fp, true
}

// gitConfig reads a key from .git/config without running git. It handles
// the plain `[core]` section only, which is where hooksPath lives.
func gitConfig(root, key string) string {
	data, err := os.ReadFile(filepath.Join(root, ".git", "config")) //nolint:gosec // G304: the repository's own config
	if err != nil {
		return ""
	}
	section, name, _ := strings.Cut(key, ".")
	in := false
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			in = strings.EqualFold(strings.Trim(line, "[] "), section)
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if in && ok && strings.EqualFold(strings.TrimSpace(k), name) {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// Conflicts returns "file: block" for every hand-edited block or file that was kept.
func (p *Plan) Conflicts() []string {
	var out []string
	for _, f := range p.Files {
		for _, c := range f.Changes {
			if c.Action == merge.Conflict {
				out = append(out, f.Path+": "+c.ID)
			}
		}
	}
	return out
}

// Apply writes the files for which approve returns true, then the state
// file. It returns the paths written or deleted. When a write fails, the
// state still records the files written before it. It first checks that every
// folder it may write to is writable, so a read-only folder (a sandbox's)
// stops it before any file changes instead of leaving a half-applied setup.
func (p *Plan) Apply(approve func(FilePlan) bool) ([]string, error) {
	if err := p.checkWritable(); err != nil {
		return nil, err
	}
	var written []string
	for _, f := range p.Files {
		if !f.Pending() || !approve(f) {
			continue
		}
		if err := f.write(); err != nil {
			// Save what was written: without a state entry, those files
			// would look like the user's own edits and stop updating.
			if len(written) > 0 {
				if serr := p.state.Save(p.Root); serr != nil {
					err = errors.Join(err, fmt.Errorf("save %s: %w", state.Path, serr))
				}
			}
			return written, err
		}
		written = append(written, f.Path)
		p.record(f)
	}
	if len(written) == 0 {
		return nil, nil
	}
	// Files that needed no write still refresh their state entry, e.g. a
	// generated file that already matched or one deleted outside SeniorKit.
	for _, f := range p.Files {
		if !f.Pending() {
			p.record(f)
		}
	}
	if err := p.state.Save(p.Root); err != nil {
		return written, fmt.Errorf("save %s: %w", state.Path, err)
	}
	return written, nil
}

// checkWritable probes each folder a pending file lives in, once per folder,
// plus the state file's.
func (p *Plan) checkWritable() error {
	seen := map[string]bool{}
	paths := []string{state.Path}
	for _, f := range p.Files {
		if f.Pending() {
			paths = append(paths, f.Path)
		}
	}
	for _, rel := range paths {
		dir := path.Dir(rel)
		if seen[dir] {
			continue
		}
		seen[dir] = true
		if err := fsx.CanWriteIn(p.Root, rel); err != nil {
			return fmt.Errorf("nothing was written: %w", err)
		}
	}
	return nil
}

// StackChanged reports a project set up before whose detected packs or
// facets changed although no generated file did, e.g. a facet that only
// feeds commands the project already has.
func (p *Plan) StackChanged() bool {
	if p.Previous == nil {
		return false
	}
	return !slices.Equal(p.Previous.Packs, p.Detection.Packs) || !maps.EqualFunc(p.Previous.Facets, p.Detection.Facets, slices.Equal[[]string])
}

// SaveStack records the detected packs and facets when they are all that
// changed, so the audit stops reporting the config as stale.
func (p *Plan) SaveStack() error {
	if p.Pending() || (!p.StackChanged() && !p.released) {
		return nil
	}
	for _, f := range p.Files {
		p.record(f)
	}
	if err := p.state.Save(p.Root); err != nil {
		return fmt.Errorf("save %s: %w", state.Path, err)
	}
	return nil
}

func (p *Plan) record(f FilePlan) {
	if !f.track || f.keep || f.Status == StatusSkipped {
		return
	}
	if f.next == nil {
		delete(p.state.Files, f.Path)
		return
	}
	p.state.Files[f.Path] = *f.next
}

// write applies the plan inside the project root only: a path that leaves
// it, through ".." or a symlinked folder, is an error.
func (f FilePlan) write() error {
	if f.Status == StatusDelete {
		if err := fsx.RemoveIn(f.root, f.Path); err != nil {
			return err
		}
		fsx.RemoveEmptyParentsIn(f.root, f.Path)
		return nil
	}
	return fsx.WriteFileAtomicIn(f.root, f.Path, f.After, f.mode)
}

// owned returns the block ids SeniorKit is responsible for after a write:
// everything still in the file plus blocks the user deleted on purpose.
func owned(changes []merge.Change) []string {
	var ids []string
	for _, c := range changes {
		if c.Action != merge.Remove {
			ids = append(ids, c.ID)
		}
	}
	return ids
}

// LineCount returns the number of lines in content.
func LineCount(content []byte) int {
	return strings.Count(string(content), "\n")
}

// maxAdditions bounds an additions file: it is read into the agent's prompt
// every time the agent starts.
const maxAdditions = 32 << 10

// agentAdditions reads each team member's additions file
// (render.AdditionsPath), the user's own instructions that SeniorKit appends
// to the member's built-in agent. A missing file means none.
func agentAdditions(root string, team []render.Member) (map[string]string, error) {
	out := map[string]string{}
	for _, m := range team {
		rel := render.AdditionsPath(m.Name)
		info, err := os.Lstat(filepath.Join(root, filepath.FromSlash(rel)))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		} else if err != nil {
			return nil, fmt.Errorf("%s: %w", rel, err)
		}
		// A symlink could pull another file, such as a git-ignored .env,
		// into the agent file that is committed and sent to the model.
		if !info.Mode().IsRegular() || fsx.SymlinkedParent(root, rel) != "" {
			return nil, fmt.Errorf("%s must be a regular file, not a symlink or inside a symlinked folder: its text goes into a committed agent file", rel)
		}
		data, err := fsx.ReadFileIn(root, rel)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", rel, err)
		}
		text := strings.ReplaceAll(string(data), "\r\n", "\n")
		switch {
		case len(data) > maxAdditions:
			return nil, fmt.Errorf("%s is larger than %d KB: keep an agent's additions short, it reads them every time it starts", rel, maxAdditions>>10)
		case !utf8.ValidString(text):
			return nil, fmt.Errorf("%s is not UTF-8 text", rel)
		case strings.HasPrefix(text, "---\n"):
			return nil, fmt.Errorf("%s starts with frontmatter: write only the instructions to add to the %s agent, no --- block", rel, m.Name)
		}
		out[m.Name] = text
	}
	return out, nil
}
