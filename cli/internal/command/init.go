package command

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/burhon97/senior-kit/cli/internal/buildinfo"
	"github.com/burhon97/senior-kit/cli/internal/detect"
	"github.com/burhon97/senior-kit/cli/internal/diff"
	"github.com/burhon97/senior-kit/cli/internal/generate"
	"github.com/burhon97/senior-kit/cli/internal/host"
	"github.com/burhon97/senior-kit/cli/internal/merge"
	"github.com/burhon97/senior-kit/cli/internal/render"
)

// isInteractive reports whether we can prompt: stdin and stdout are terminals.
// Tests replace it.
var isInteractive = func(in io.Reader, out io.Writer) bool {
	fi, ok1 := in.(*os.File)
	fo, ok2 := out.(*os.File)
	return ok1 && ok2 && term.IsTerminal(int(fi.Fd())) && term.IsTerminal(int(fo.Fd()))
}

type planFlags struct {
	dir      string
	dryRun   bool
	yes      bool
	asJSON   bool
	resets   []string
	gitHooks bool
	bundled  string
	agent    string
}

func newInitCmd() *cobra.Command {
	var f planFlags
	cmd := &cobra.Command{
		Use:   "init",
		Short: "Detect the stack and set the project up for Claude Code or Codex",
		Long: `Scans the project, detects its stack, and generates a lean AGENTS.md (and CLAUDE.md for
Claude Code) and hooks that block secrets, failing checks, and vulnerable dependencies
before a commit: in .claude/ for Claude Code, in .codex/ for Codex.

It also works out the agent team the project needs (a developer and a reviewer per side,
a security reviewer, a test writer, and a QA engineer when the project runs as an app) and
writes a built-in agent for each (.claude/agents/, .codex/agents/), so the team works
offline. /seniorkit:init then searches the web for agents and skills, compares what it
finds, and installs the best ones after you approve; each agent then lists its own skills.
For Go and TypeScript frontends SeniorKit also carries a reviewed fallback skill set, used
where the search finds nothing better, or with --bundled-skills all when there is no web
search. An agent or skill you edit or replace is yours: SeniorKit leaves it alone.

SeniorKit sets the project up for the AI tool it runs in: started from Claude Code it
writes the Claude Code files, from Codex the Codex files. A project already set up for one
tool keeps it when the other runs init. From a plain terminal it uses the tools the project
already has, else the ones installed. --agent claude|codex|both chooses explicitly; a tool
left out loses SeniorKit's hooks (its other settings stay).

Nothing is written without consent: every change is shown as a diff first. In a terminal
you confirm each file; elsewhere pass --yes. Content outside the seniorkit markers is
never modified, and managed blocks you edited by hand are kept and reported.

Exit codes: 0 done (or nothing to change), 1 error, 3 changes pending (not confirmed).`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runPlan(cmd, "init", f)
		},
	}
	addPlanFlags(cmd, &f)
	return cmd
}

func addPlanFlags(cmd *cobra.Command, f *planFlags) {
	cmd.Flags().StringVarP(&f.dir, "dir", "C", ".", "project root")
	cmd.Flags().BoolVar(&f.dryRun, "dry-run", false, "show the changes without writing")
	cmd.Flags().BoolVarP(&f.yes, "yes", "y", false, "apply all changes without prompting")
	cmd.Flags().BoolVar(&f.asJSON, "json", false, "print the plan as JSON (schemas/cli-output.v1.json)")
	cmd.Flags().StringArrayVar(&f.resets, "reset-block", nil,
		"overwrite hand edits: FILE:BLOCK for CLAUDE.md/AGENTS.md, or a generated FILE such as .claude/settings.json (repeatable)")
	cmd.Flags().StringVar(&f.bundled, "bundled-skills", "",
		"install SeniorKit's fallback skills, for when the web search found nothing better or is not available: all, none, or names separated by commas (default: the project's saved choice, none at first)")
	cmd.Flags().BoolVar(&f.gitHooks, "git-hooks", false,
		"also install .git/hooks/pre-commit so commits from any tool (Codex, a terminal) run the checks")
	cmd.Flags().StringVar(&f.agent, "agent", "",
		"the AI tools to set up: claude, codex, or both (default: the one SeniorKit runs in, plus those already set up)")
	cmd.MarkFlagsMutuallyExclusive("dry-run", "yes")
}

// detectHost and installedHosts are replaced by tests.
var (
	detectHost     = host.Detect
	installedHosts = host.Installed
)

// hostOptions fills the AI-tool choice for a plan: --agent, else
// $SENIORKIT_AGENT, else detection.
func hostOptions(flag string, opts *generate.Options) error {
	for _, v := range []struct{ val, from string }{{flag, "--agent"}, {os.Getenv(host.EnvOverride), "$" + host.EnvOverride}} {
		if v.val == "" {
			continue
		}
		hs, ok := host.Parse(v.val)
		if !ok {
			return fmt.Errorf("%s %q: want claude, codex, or both", v.from, v.val)
		}
		opts.Hosts, opts.HostsFrom = hs, v.from
		return nil
	}
	d := detectHost()
	opts.Running, opts.RunningWhy = d.Host, d.Why
	if d.Host == "" {
		opts.Installed = installedHosts()
	}
	return nil
}

func runPlan(cmd *cobra.Command, name string, f planFlags) error {
	resets, err := parseResets(f.resets)
	if err != nil {
		return &ExitError{Code: ExitFailure, Err: err}
	}
	opts := generate.Options{Reset: resets, ToolVersion: buildinfo.Version, GitHooks: f.gitHooks, RestoreMissing: name == "init", Bundled: f.bundled}
	if err := hostOptions(f.agent, &opts); err != nil {
		return &ExitError{Code: ExitFailure, Err: err}
	}
	plan, err := generate.Build(f.dir, opts)
	if err != nil {
		return &ExitError{Code: ExitFailure, Err: err}
	}
	if name == "update" && plan.Previous == nil {
		return &ExitError{Code: ExitFailure, Err: fmt.Errorf("no %s in %s: run `seniorkit init` first", ".seniorkit/state.json", plan.Root)}
	}

	in, out, errOut := cmd.InOrStdin(), cmd.OutOrStdout(), cmd.ErrOrStderr()
	interactive := !f.asJSON && !f.yes && !f.dryRun && isInteractive(in, out)
	color := interactive && os.Getenv("NO_COLOR") == ""

	if !f.asJSON {
		if name == "update" {
			printSince(out, plan)
		} else {
			printDetection(out, plan.Detection)
		}
		if len(plan.Detection.Packs) > 0 {
			printTeam(out, plan.Team, plan.Hosts)
			fmt.Fprintf(out, "Setting up for %s (%s).\n\n", hostNames(plan.Hosts), plan.HostsWhy)
		}
		if len(plan.Detection.Packs) == 0 {
			fmt.Fprintf(out, "No source code or manifest of a known language found in %s. Nothing to do yet: add the project's first files, then run init again.\n", plan.Root)
			return nil
		}
	}

	var applied []string
	switch {
	case f.dryRun:
	case !plan.Pending():
		// Only the detected stack changed: record it, so audit stops calling the config stale.
		if f.yes || interactive {
			err = plan.SaveStack()
		}
	case f.yes:
		applied, err = plan.Apply(func(generate.FilePlan) bool { return true })
	case interactive:
		reader := bufio.NewReader(in)
		skillOK := map[string]bool{} // a skill is many files: asked once
		applied, err = plan.Apply(func(fp generate.FilePlan) bool {
			if fp.Skill != "" {
				ok, asked := skillOK[fp.Skill]
				if !asked {
					fmt.Fprint(out, describeSkill(plan, fp.Skill))
					ok = confirm(reader, out, fmt.Sprintf("Apply changes to the %s skill?", fp.Skill))
					skillOK[fp.Skill] = ok
				}
				return ok
			}
			fmt.Fprint(out, describeFile(fp, color))
			return confirm(reader, out, fmt.Sprintf("Apply changes to %s?", fp.Path))
		})
	}
	if err != nil {
		if errors.Is(err, fs.ErrPermission) && slices.Contains(plan.Hosts, host.Codex) {
			err = fmt.Errorf("%w\nCodex's sandbox keeps .codex/, .agents/, and .git/ read-only. Run this command again with approval to leave the sandbox (Codex asks you), or run `seniorkit %s --yes --agent %s` in a terminal in this folder (--agent keeps the AI tools this plan sets up); do not apply it in a copy of the project", err, name, agentFlag(plan.Hosts))
		}
		return &ExitError{Code: ExitFailure, Err: err}
	}
	pending := plan.Pending() && len(applied) < countPending(plan)

	if f.asJSON {
		if err := writeJSON(out, name, plan, applied, pending); err != nil {
			return &ExitError{Code: ExitFailure, Err: err}
		}
	} else {
		if !interactive {
			shown := map[string]bool{}
			for _, fp := range plan.Files {
				switch {
				case fp.Skill == "":
					fmt.Fprint(out, describeFile(fp, color))
				case !shown[fp.Skill]:
					shown[fp.Skill] = true
					fmt.Fprint(out, describeSkill(plan, fp.Skill))
				}
			}
		}
		printConflicts(errOut, plan, name)
		printSummary(out, name, plan, applied, f, interactive)
		printCodexTip(out, plan)
	}

	if pending && !f.dryRun && !interactive {
		return &ExitError{Code: ExitPending}
	}
	return nil
}

// printCodexTip points a Codex project to `seniorkit setup` when the
// $seniorkit-* skills are not installed for this user.
func printCodexTip(w io.Writer, p *generate.Plan) {
	if !slices.Contains(p.Hosts, host.Codex) {
		return
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return
	}
	if _, err := os.Stat(filepath.Join(codexSkillsDir(home), "seniorkit-init", "SKILL.md")); err == nil {
		return
	}
	fmt.Fprintln(w, "Tip: run `seniorkit setup` in a terminal to add SeniorKit's commands to Codex ($seniorkit-init, $seniorkit-plan, $seniorkit-build, ...).")
	fmt.Fprintln(w, "Codex runs the project's hooks after you trust them: type /hooks in Codex.")
}

func hostNames(hs []string) string {
	out := make([]string, 0, len(hs))
	for _, h := range hs {
		out = append(out, host.Name(h))
	}
	return strings.Join(out, " and ")
}

func countPending(p *generate.Plan) int {
	n := 0
	for _, f := range p.Files {
		if f.Pending() {
			n++
		}
	}
	return n
}

func parseResets(specs []string) (map[string][]string, error) {
	out := map[string][]string{}
	for _, s := range specs {
		file, block, ok := strings.Cut(s, ":")
		if !ok {
			block = generate.WholeFileID // a generated file such as .claude/agents/x.md
		}
		if file == "" || block == "" || (!ok && slices.ContainsFunc(render.Targets, func(t render.Target) bool { return t.File == file })) {
			return nil, fmt.Errorf("--reset-block %q: want FILE:BLOCK (e.g. CLAUDE.md:security) or a generated FILE", s)
		}
		out[file] = append(out[file], block)
	}
	return out, nil
}

// printTeam lists the agents the project needs and whose each one is.
func printTeam(w io.Writer, team []render.Member, hosts []string) {
	names := make([]string, len(team))
	for i, m := range team {
		names[i] = m.Name
		switch m.Agent {
		case render.AgentOwn:
			names[i] += " (yours)"
		case render.AgentNone:
			names[i] += " (deleted, kept deleted)"
		}
	}
	fmt.Fprintf(w, "Agent team: %s.\n", strings.Join(names, ", "))
	fmt.Fprintln(w, "SeniorKit writes a built-in agent for each one that is not yours; "+skillsCommand(hosts)+" searches the web for the best agents and skills for each one and installs the ones you approve (without web search: --bundled-skills all installs SeniorKit's fallback skills, where the stack has them).")
	fmt.Fprintln(w)
}

func printDetection(w io.Writer, det *detect.Result) {
	if len(det.Packs) == 0 {
		return
	}
	var packs []string
	for _, p := range det.Packs {
		packs = append(packs, p.ID+" "+p.Version)
	}
	fmt.Fprintf(w, "Detected packs: %s\n", strings.Join(packs, ", "))
	for _, k := range sortedKeys(det.Facets) {
		if k == "script" {
			continue // noisy; visible in --json
		}
		fmt.Fprintf(w, "  %-16s %s\n", k+":", strings.Join(det.Facets[k], ", "))
	}
	if len(det.Workspaces) > 0 {
		fmt.Fprintln(w, "Workspaces:")
		for _, ws := range det.Workspaces {
			dir := ws.Dir
			if dir == "" {
				dir = "."
			}
			fmt.Fprintf(w, "  %-16s %s\n", dir, strings.Join(ws.Packs, ", "))
		}
	}
	fmt.Fprintln(w)
}

// printSince is update's "what changed" summary.
func printSince(w io.Writer, p *generate.Plan) {
	added, removed := p.FacetDelta()
	if len(added)+len(removed) == 0 {
		fmt.Fprintln(w, "Stack unchanged since the last run.")
		return
	}
	fmt.Fprintln(w, "Stack changes since the last run:")
	for _, f := range added {
		fmt.Fprintf(w, "  + %s\n", strings.Replace(f, "=", ": ", 1))
	}
	for _, f := range removed {
		fmt.Fprintf(w, "  - %s\n", strings.Replace(f, "=", ": ", 1))
	}
	fmt.Fprintf(w, "  → %d rule(s) added, %d removed\n\n", len(p.RulesAdded), len(p.RulesRemoved))
}

// describeSkill is one line for a fallback skill: its files are reference
// documents, shown as a count instead of a diff of each one.
func describeSkill(p *generate.Plan, skill string) string {
	var dir string
	counts := map[generate.Status]int{}
	total, yours := 0, 0
	for _, fp := range p.Files {
		if fp.Skill != skill {
			continue
		}
		if dir == "" {
			if i := strings.Index(fp.Path, "/"+skill+"/"); i >= 0 {
				dir = fp.Path[:i+len(skill)+2]
			}
		}
		total++
		counts[fp.Status]++
		if fp.Reason != "" {
			yours++
		}
	}
	var parts []string
	for _, st := range []generate.Status{generate.StatusCreate, generate.StatusUpdate, generate.StatusDelete, generate.StatusSkipped} {
		if n := counts[st]; n > 0 {
			parts = append(parts, fmt.Sprintf("%s %d", st, n))
		}
	}
	what := "up to date"
	if len(parts) > 0 {
		what = strings.Join(parts, ", ")
	}
	if yours > 0 {
		what += fmt.Sprintf("; %d yours, left alone", yours)
	}
	return fmt.Sprintf("%s: fallback skill, %d file(s): %s\n", dir, total, what)
}

func describeFile(fp generate.FilePlan, color bool) string {
	var b strings.Builder
	switch fp.Status {
	case generate.StatusSkipped:
		fmt.Fprintf(&b, "%s: skipped (%s)\n", fp.Path, fp.Reason)
	case generate.StatusUnchanged:
		if len(fp.Changes) == 1 && fp.Changes[0].Action == merge.KeptDeleted {
			fmt.Fprintf(&b, "%s: deleted by you, not re-created (to restore it, run: seniorkit init --reset-block %s)\n", fp.Path, fp.Path)
			break
		}
		if fp.Reason != "" {
			fmt.Fprintf(&b, "%s: %s\n", fp.Path, fp.Reason)
			break
		}
		fmt.Fprintf(&b, "%s: up to date\n", fp.Path)
	default:
		fmt.Fprintf(&b, "%s: %s (%s)\n", fp.Path, fp.Status, summarizeBlocks(fp.Changes))
		b.WriteString(diff.Unified(fp.Path, fp.Before, fp.After, color))
		b.WriteString("\n")
	}
	return b.String()
}

func summarizeBlocks(changes []merge.Change) string {
	counts := map[merge.Action]int{}
	var order []merge.Action
	for _, c := range changes {
		if counts[c.Action] == 0 {
			order = append(order, c.Action)
		}
		counts[c.Action]++
	}
	var parts []string
	for _, a := range order {
		parts = append(parts, fmt.Sprintf("%d %s", counts[a], a))
	}
	return strings.Join(parts, ", ")
}

func printConflicts(w io.Writer, p *generate.Plan, name string) {
	for _, c := range p.Conflicts() {
		file, block, _ := strings.Cut(c, ": ")
		if block == generate.WholeFileID {
			fmt.Fprintf(w, "! %s differs from what SeniorKit generates (edited by hand, or not SeniorKit's), so it was kept.\n", file)
			fmt.Fprintf(w, "  To replace it with the generated version, run: seniorkit %s --reset-block %s\n", name, file)
			continue
		}
		fmt.Fprintf(w, "! %s: block %q was edited by hand, so your version was kept.\n", file, block)
		fmt.Fprintf(w, "  Move custom rules outside the markers, then run: seniorkit %s --reset-block %s:%s\n", name, file, block)
	}
}

func printSummary(w io.Writer, name string, p *generate.Plan, applied []string, f planFlags, interactive bool) {
	n := countPending(p)
	// Counted for the user: a skill is one thing, however many files it has.
	files, skills := 0, map[string]bool{}
	for _, fp := range p.Files {
		switch {
		case !fp.Pending():
		case fp.Skill != "":
			skills[fp.Skill] = true
		default:
			files++
		}
	}
	changes := fmt.Sprintf("%d file(s)", files)
	if len(skills) > 0 {
		changes += fmt.Sprintf(" and %d fallback skill(s)", len(skills))
	}
	switch {
	case n == 0 && name == "update":
		fmt.Fprintln(w, "Up to date.")
	case n == 0:
		fmt.Fprintln(w, "No changes.")
	case len(applied) > 0:
		var wrote, deleted, skills []string
		for _, path := range applied {
			i := slices.IndexFunc(p.Files, func(fp generate.FilePlan) bool { return fp.Path == path })
			switch {
			case i >= 0 && p.Files[i].Skill != "":
				if !slices.Contains(skills, p.Files[i].Skill) {
					skills = append(skills, p.Files[i].Skill)
				}
			case i >= 0 && p.Files[i].Status == generate.StatusDelete:
				deleted = append(deleted, path)
			default:
				wrote = append(wrote, path)
			}
		}
		if len(skills) > 0 {
			fmt.Fprintf(w, "Fallback skills changed: %s.\n", strings.Join(skills, ", "))
		}
		if len(wrote) > 0 {
			fmt.Fprintf(w, "Wrote %s.\n", strings.Join(wrote, ", "))
		}
		if len(deleted) > 0 {
			fmt.Fprintf(w, "Deleted %s.\n", strings.Join(deleted, ", "))
		}
	case f.dryRun:
		fmt.Fprintf(w, "Dry run: %s would change.\n", changes)
	case interactive:
		fmt.Fprintln(w, "No files written.")
	default:
		fmt.Fprintf(w, "Not a terminal, so nothing was written: %s would change. Re-run with --yes to apply.\n", changes)
	}
}

func confirm(r *bufio.Reader, w io.Writer, question string) bool {
	fmt.Fprintf(w, "%s [y/N] ", question)
	line, err := r.ReadString('\n')
	if err != nil && line == "" {
		fmt.Fprintln(w)
		return false
	}
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "y", "yes":
		return true
	}
	return false
}

type jsonFile struct {
	Path   string         `json:"path"`
	Status string         `json:"status"`
	Reason string         `json:"reason,omitempty"`
	Blocks []merge.Change `json:"blocks"`
	Diff   string         `json:"diff"`
	// Skill names the fallback skill the file belongs to; such files carry
	// no diff (they are reference documents, many per skill).
	Skill string `json:"skill,omitempty"`
}

type jsonOutput struct {
	SchemaVersion int                 `json:"schemaVersion"`
	Command       string              `json:"command"`
	ToolVersion   string              `json:"toolVersion"`
	Root          string              `json:"root"`
	Packs         []detect.PackRef    `json:"packs"`
	Facets        detect.Facets       `json:"facets"`
	Evidence      map[string][]string `json:"evidence"`
	Workspaces    []detect.Workspace  `json:"workspaces,omitempty"`
	Team          []render.Member     `json:"team"`
	// BundledSkills are SeniorKit's fallback skills that fit this project.
	BundledSkills []generate.BundledSkill `json:"bundledSkills"`
	Hosts         []string                `json:"hosts"`
	HostsWhy      string                  `json:"hostsWhy"`
	Files         []jsonFile              `json:"files"`
	Conflicts     []string                `json:"conflicts"`
	Applied       []string                `json:"applied"`
	Pending       bool                    `json:"pending"`
	Since         *jsonSince              `json:"since,omitempty"`
}

type jsonSince struct {
	FacetsAdded   []string `json:"facetsAdded"`
	FacetsRemoved []string `json:"facetsRemoved"`
	RulesAdded    []string `json:"rulesAdded"`
	RulesRemoved  []string `json:"rulesRemoved"`
}

func writeJSON(w io.Writer, name string, p *generate.Plan, applied []string, pending bool) error {
	o := jsonOutput{
		SchemaVersion: 1,
		Command:       name,
		ToolVersion:   buildinfo.Version,
		Root:          p.Root,
		Packs:         p.Detection.Packs,
		Facets:        p.Detection.Facets,
		Evidence:      p.Detection.Evidence,
		Workspaces:    p.Detection.Workspaces,
		Team:          nonNil(p.Team),
		BundledSkills: nonNil(p.Bundled),
		Hosts:         nonNil(p.Hosts),
		HostsWhy:      p.HostsWhy,
		Files:         []jsonFile{},
		Conflicts:     nonNil(p.Conflicts()),
		Applied:       nonNil(applied),
		Pending:       pending,
	}
	if p.Previous != nil {
		added, removed := p.FacetDelta()
		o.Since = &jsonSince{nonNil(added), nonNil(removed), nonNil(p.RulesAdded), nonNil(p.RulesRemoved)}
	}
	for _, f := range p.Files {
		jf := jsonFile{Path: f.Path, Status: string(f.Status), Reason: f.Reason, Blocks: f.Changes, Skill: f.Skill}
		if f.Skill == "" {
			jf.Diff = diff.Unified(f.Path, f.Before, f.After, false)
		}
		if jf.Blocks == nil {
			jf.Blocks = []merge.Change{}
		}
		o.Files = append(o.Files, jf)
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(o)
}

func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

func sortedKeys(m detect.Facets) []string {
	return slices.Sorted(maps.Keys(m))
}

// agentFlag is the --agent value that sets up exactly hosts.
func agentFlag(hosts []string) string {
	switch {
	case slices.Contains(hosts, host.Claude) && slices.Contains(hosts, host.Codex):
		return "both"
	case slices.Contains(hosts, host.Codex):
		return host.Codex
	default:
		return host.Claude
	}
}

// skillsCommand names the skills command the way the user types it in the
// AI tools the plan sets up.
func skillsCommand(hosts []string) string {
	switch agentFlag(hosts) {
	case "both":
		return "/seniorkit:skills (Codex: $seniorkit-skills)"
	case host.Codex:
		return "$seniorkit-skills"
	default:
		return "/seniorkit:skills"
	}
}
