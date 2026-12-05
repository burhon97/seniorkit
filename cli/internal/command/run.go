package command

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/signal"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/burhon97/seniorkit/cli/internal/buildinfo"
	"github.com/burhon97/seniorkit/cli/internal/generate"
	"github.com/burhon97/seniorkit/cli/internal/host"
	"github.com/burhon97/seniorkit/cli/internal/run"
	"github.com/burhon97/seniorkit/cli/internal/state"
)

type runFlags struct {
	dir     string
	dryRun  bool
	yes     bool
	asJSON  bool
	status  bool
	noWait  bool
	max     int
	plan    string
	decides []string
	maxCPU  int
	minRAM  float64
	minDisk float64
	agent   string
	model   string
	approve []string
	reject  []string
	skip    []string
}

func newRunCmd() *cobra.Command {
	var f runFlags
	cmd := &cobra.Command{
		Use:   "run",
		Short: "Build the plan's ready tasks in parallel, as many as your AI usage limits allow",
		Long: `Reads the task plan in plan/, finds the tasks whose dependencies are done and that do not
conflict (same Area, or a change to the database or dependencies, runs alone), and builds them
at the same time: each in its own git worktree, each by a headless session running SeniorKit's
build (Claude Code: /seniorkit:build; Codex: $seniorkit-build). Finished tasks are checked for
secrets and merged one at a time onto your branch as one checkpoint each, with the project's
checks after every merge.

The tasks run in the AI tool the project is set up for; with both, the one SeniorKit runs in,
else Claude Code. --agent chooses. Codex tasks run in its workspace-write sandbox, allowed to
write what a commit needs in the repository's git folder (objects, the task branches' refs,
and the task's own worktree folder; never its config, its hooks, or your branches) and the
package and build tools' own cache folders, and to use the network. Each run's status and
rebase scratch are kept in SeniorKit's config folder, and a Codex run refuses to start if that
overlaps anything a task may write. Claude Code tasks may run only the SeniorKit commands
the build reads, and test the running app with seniorkit fetch --local instead of curl. When a
task ends, whatever it left running is stopped. SeniorKit rebases its commit in a worktree of
its own, without hooks, only if its branch is a plain branch of commits on top of where the
task started, and merges nothing more if your branch moved during the run in a way the run
did not make.

How many run at once follows your plan and the usage left in its five-hour and weekly windows,
which Claude Code reports in its sessions and Codex in its session logs. SeniorKit learns what
a task really costs on your plan and keeps a reserve free. A task that reaches a limit pauses
and continues in the same session after the reset; with --no-wait the run stops instead.
Nothing is pushed.

Each task runs on the cheapest model that can do it: Claude Code's Haiku for simple, bounded
work (docs, copy, styling), Sonnet for ordinary features, fixes, and tests, and Opus for
architecture, security, money, data migrations, and hard debugging. In Codex, SeniorKit reads
the models your account offers and the reasoning levels each supports from Codex's app server,
runs light tasks on a smaller model when there is one, and picks low, medium, or high reasoning
(always one the model supports). The plan's Model line, rules in .seniorkit/models.json, and
--model change the pick. Every subagent of a task runs on the task's model; in Codex, the run
also stops a task whose agent starts a stronger model by itself. An agent that finds its model
is not enough asks for a stronger one and waits: it continues on the stronger model only after
you approve with --approve-model, and never on silence. --reject-model keeps its model, --skip
skips the task.

Without --yes it only shows what it would start (Claude Code: one tiny AI call checks the usage;
Codex: its app server reports it without using tokens).

Exit codes: 0 done, 1 error, 3 tasks would start (not confirmed).`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error { return runRun(cmd, f) },
	}
	fl := cmd.Flags()
	fl.StringVarP(&f.dir, "dir", "C", ".", "project root")
	fl.BoolVar(&f.dryRun, "dry-run", false, "show what would start, without starting anything")
	fl.BoolVarP(&f.yes, "yes", "y", false, "start the tasks")
	fl.BoolVar(&f.asJSON, "json", false, "print the report as JSON")
	fl.BoolVar(&f.status, "status", false, "show the progress of the current or last run")
	fl.BoolVar(&f.noWait, "no-wait", false, "stop instead of waiting when a usage limit blocks the next task")
	fl.IntVar(&f.max, "max", 0, fmt.Sprintf("the most tasks to run at once (default %d, or maxParallel in %s)", run.DefaultMax, run.RoutingPath))
	fl.StringVar(&f.model, "model", "", "run every task on this model: haiku, sonnet, or opus (Codex: low, medium, or high reasoning); default: chosen per task")
	fl.StringArrayVar(&f.approve, "approve-model", nil, "approve the stronger model a task asked for, by task id or all (repeatable)")
	fl.StringArrayVar(&f.reject, "reject-model", nil, "decline a task's request for a stronger model; it continues on its model (repeatable)")
	fl.StringArrayVar(&f.skip, "skip", nil, "skip a task that asked for a stronger model (repeatable)")
	fl.StringVar(&f.plan, "plan", "", "your Claude or Codex plan, when SeniorKit cannot detect it: "+tierList()+" (remembered)")
	fl.StringVar(&f.agent, "agent", "", "the AI tool that runs the tasks: claude or codex (default: the project's, or the one SeniorKit runs in)")
	fl.StringArrayVar(&f.decides, "decide", nil, `an answer for a task that needs a decision, as T-3="text" (repeatable)`)
	fl.IntVar(&f.maxCPU, "max-cpu", 75, "the share of all CPU cores, in percent, that may be busy before no more agents start")
	fl.Float64Var(&f.minRAM, "min-free-ram", 0, "GB of memory always left free (default: the larger of 2 GB and 15% of the RAM)")
	fl.Float64Var(&f.minDisk, "min-free-disk", 5, "GB of disk always left free")
	cmd.MarkFlagsMutuallyExclusive("dry-run", "yes", "status")
	return cmd
}

func tierList() string {
	names := make([]string, len(run.Tiers))
	for i, t := range run.Tiers {
		names[i] = string(t)
	}
	return strings.Join(names, ", ")
}

func runRun(cmd *cobra.Command, f runFlags) error {
	agent, err := chooseRunAgent(f.dir, f.agent)
	if err != nil {
		return &ExitError{Code: ExitFailure, Err: err}
	}
	opts := run.Options{Dir: f.dir, Max: f.max, Wait: !f.noWait, Decisions: map[string]string{}, Agent: agent, ModelDecisions: map[string]string{}}
	if f.max < 0 {
		return &ExitError{Code: ExitFailure, Err: fmt.Errorf("--max must be 1 or more")}
	}
	if m := strings.ToLower(f.model); m != "" && m != "auto" {
		t, ok := run.ParseModelTier(m)
		if !ok {
			return &ExitError{Code: ExitFailure, Err: fmt.Errorf("unknown --model %q: use haiku, sonnet, or opus (or low, medium, high for Codex), or auto", f.model)}
		}
		opts.Model = t
	}
	for decision, ids := range map[string][]string{run.ModelApprove: f.approve, run.ModelReject: f.reject, run.ModelSkip: f.skip} {
		for _, id := range ids {
			if id != "all" && !strings.HasPrefix(id, "T-") {
				return &ExitError{Code: ExitFailure, Err: fmt.Errorf("--%s-model %q: use a task id such as T-3, or all", decision, id)}
			}
			if prev, dup := opts.ModelDecisions[id]; dup && prev != decision {
				return &ExitError{Code: ExitFailure, Err: fmt.Errorf("%s has two model answers: %s and %s", id, prev, decision)}
			}
			opts.ModelDecisions[id] = decision
		}
	}
	if f.maxCPU < 10 || f.maxCPU > 100 || f.minRAM < 0 || f.minDisk < 0 {
		return &ExitError{Code: ExitFailure, Err: fmt.Errorf("--max-cpu must be 10 to 100, and --min-free-ram and --min-free-disk not negative")}
	}
	opts.Thresholds = run.Thresholds{MaxCPU: float64(f.maxCPU) / 100, MinFreeRAM: uint64(f.minRAM * (1 << 30)), MinFreeDisk: uint64(f.minDisk * (1 << 30))}
	if f.plan != "" {
		t := run.Tier(strings.ToLower(f.plan))
		valid := false
		for _, k := range run.Tiers {
			valid = valid || k == t
		}
		if !valid {
			return &ExitError{Code: ExitFailure, Err: fmt.Errorf("unknown --plan %q: use one of %s", f.plan, tierList())}
		}
		if codexPlan := strings.HasPrefix(string(t), "codex-"); t != run.TierAPI && codexPlan != (agent.Name() == host.Codex) {
			return &ExitError{Code: ExitFailure, Err: fmt.Errorf("--plan %q is not a %s plan; the tasks run in %s", f.plan, agentShort(agent.Name()), agentLabel(agent.Name()))}
		}
		opts.Tier = t
	}
	for _, d := range f.decides {
		id, text, ok := strings.Cut(d, "=")
		if !ok || !strings.HasPrefix(id, "T-") || strings.TrimSpace(text) == "" {
			return &ExitError{Code: ExitFailure, Err: fmt.Errorf(`--decide %q: use T-3="your answer"`, d)}
		}
		opts.Decisions[id] = strings.TrimSpace(text)
	}
	out := cmd.OutOrStdout()
	ctx := cmd.Context()
	if ctx == nil {
		ctx = context.Background()
	}

	switch {
	case f.status:
		rep, err := run.StatusOf(ctx, opts)
		if err != nil {
			return &ExitError{Code: ExitFailure, Err: err}
		}
		return printRun(out, rep, f.asJSON, "status")
	case !f.yes:
		rep, err := run.Preview(ctx, opts)
		if err != nil {
			return &ExitError{Code: ExitFailure, Err: err}
		}
		if err := printRun(out, rep, f.asJSON, "preview"); err != nil {
			return err
		}
		if len(rep.Selection.Start) > 0 && !rep.Active {
			if !f.asJSON {
				fmt.Fprintln(out, "\nRun `seniorkit run --yes` to start.")
			}
			return &ExitError{Code: ExitPending}
		}
		return nil
	}

	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	if !f.asJSON {
		opts.Progress = &stamped{w: out}
	}
	rep, err := run.Run(ctx, opts)
	if rep != nil {
		if perr := printRun(out, rep, f.asJSON, "result"); perr != nil {
			return perr
		}
		if !f.asJSON {
			stackHint(out, opts.Dir, rep)
		}
	}
	if err != nil {
		if ctx.Err() != nil {
			return &ExitError{Code: ExitFailure, Err: fmt.Errorf("stopped; running tasks are paused and continue on the next `seniorkit run --yes`")}
		}
		return &ExitError{Code: ExitFailure, Err: err}
	}
	return nil
}

// stackHint says when the tasks just merged changed the project's stack (a
// first router, a database): the rules and the agent team follow the stack,
// and only `seniorkit update` refreshes them.
func stackHint(w io.Writer, dir string, rep *run.Report) {
	if !slices.ContainsFunc(rep.Tasks, func(t *run.TaskRun) bool { return t.Status == run.StatusMerged }) {
		return
	}
	plan, err := generate.Build(dir, generate.Options{ToolVersion: buildinfo.Version})
	if err != nil || !plan.StackChanged() {
		return
	}
	team := make([]string, len(plan.Team))
	for i, m := range plan.Team {
		team[i] = m.Name
	}
	fmt.Fprintf(w, "\nThe project's stack changed with these tasks, so its rules and agent team are out of date. Run `seniorkit update` (or /seniorkit:update) to refresh them; the team becomes: %s.\n", strings.Join(team, ", "))
}

// stamped prefixes progress lines with the time.
type stamped struct{ w io.Writer }

func (s *stamped) Write(p []byte) (int, error) {
	_, err := fmt.Fprintf(s.w, "%s  %s", time.Now().Format("15:04"), p)
	return len(p), err
}

var planNames = map[run.Tier]string{
	run.TierPro: "Pro", run.TierMax5: "Max 5x", run.TierMax20: "Max 20x", run.TierTeam: "Team", run.TierTeamPremium: "Team Premium",
	run.TierEnterprise: "Enterprise", run.TierAPI: "API (pay as you go)", run.TierUnknown: "unknown",
	run.TierCodexPlus: "ChatGPT Plus", run.TierCodexPro: "ChatGPT Pro", run.TierCodexBusiness: "ChatGPT Business",
	run.TierCodexEnterprise: "ChatGPT Enterprise or Edu",
}

// chooseRunAgent picks the tool that runs the tasks: --agent, else the
// project's only tool, else (with both) the one SeniorKit runs in, else
// Claude Code.
func chooseRunAgent(dir, flag string) (run.Agent, error) {
	pick := func(h string) run.Agent {
		if h == host.Codex {
			return run.Codex{}
		}
		return run.Claude{}
	}
	if flag != "" {
		hs, ok := host.Parse(flag)
		if !ok || len(hs) != 1 {
			return nil, fmt.Errorf("--agent %q: want claude or codex", flag)
		}
		return pick(hs[0]), nil
	}
	hosts := []string{host.Claude}
	if st, err := state.Load(dir); err == nil && len(st.Hosts) > 0 {
		hosts = st.Hosts
	}
	if len(hosts) == 1 {
		return pick(hosts[0]), nil
	}
	if d := detectHost(); slices.Contains(hosts, d.Host) {
		return pick(d.Host), nil
	}
	return pick(host.Claude), nil
}

func agentLabel(name string) string {
	if name == host.Codex {
		return "Codex"
	}
	return "Claude Code"
}

func agentShort(name string) string {
	if name == host.Codex {
		return "Codex"
	}
	return "Claude"
}

var statusText = map[run.TaskStatus]string{
	run.StatusRunning: "running", run.StatusPaused: "paused at a usage limit", run.StatusDecision: "needs your decision",
	run.StatusMerged: "done and merged", run.StatusConflict: "not merged (conflict)", run.StatusChecks: "not merged (checks failed)",
	run.StatusFailed: "failed", run.StatusModel: "needs your OK for a stronger model", run.StatusBlocked: "blocked",
	run.StatusSkipped: "skipped",
}

func printRun(w io.Writer, rep *run.Report, asJSON bool, mode string) error {
	if asJSON {
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(rep)
	}
	pct := func(f float64) string { return fmt.Sprintf("%.0f%%", 100*f) }
	when := func(t time.Time) string {
		if t.IsZero() {
			return ""
		}
		return " (resets " + t.Local().Format("Mon 15:04") + ")"
	}
	fmt.Fprintf(w, "Plan: %s", planNames[rep.Tier])
	if rep.TierSource != "unknown" {
		fmt.Fprintf(w, " (%s)", rep.TierSource)
	} else {
		fmt.Fprintf(w, ": pass --plan (%s) so the first estimates fit your limits", tierList())
	}
	fmt.Fprintln(w)
	if u := rep.Usage; u.Known {
		fmt.Fprintf(w, "Usage: %s of the five-hour window%s, %s of the week%s%s\n", pct(u.FiveHour), when(u.FiveHourResets), pct(u.SevenDay), when(u.SevenDayResets), sourceText[u.Source])
	} else {
		fmt.Fprintf(w, "Usage: not available from %s (unknown, not estimated); at most 2 tasks run at once\n", agentLabel(rep.Agent))
	}
	if len(rep.Models) > 0 {
		var names []string
		for _, m := range rep.Models {
			n := m.Model
			if n == "" {
				n = m.ID
			}
			var extra []string
			if m.IsDefault {
				extra = append(extra, "default")
			}
			if len(m.Efforts) > 0 {
				extra = append(extra, strings.Join(m.Efforts, "/"))
			}
			if len(extra) > 0 {
				n += " (" + strings.Join(extra, ", ") + ")"
			}
			names = append(names, n)
		}
		fmt.Fprintf(w, "Codex models: %s\n", strings.Join(names, ", "))
	}
	if mode != "status" {
		printCapacity(w, rep)
		models := "chosen per task"
		if !rep.AutoModel {
			models = "fixed (--model, or automatic selection is off)"
		}
		upgrade := "a task that needs a stronger model waits for your OK"
		if rep.Escalation == "never" {
			upgrade = "requests for a stronger model are declined (" + run.RoutingPath + ")"
		}
		fmt.Fprintf(w, "Models: %s; %s.\n", models, upgrade)
	}
	printCodeMap(w, rep.Map)
	if mode == "status" {
		state := "finished"
		if rep.Active {
			state = fmt.Sprintf("running (process %d)", rep.PID)
		}
		fmt.Fprintf(w, "Run: %s, updated %s\n", state, rep.Updated.Local().Format("15:04"))
	}
	if mode == "preview" {
		if rep.Active {
			fmt.Fprintf(w, "A run is already going (process %d): see `seniorkit run --status`.\n", rep.PID)
		}
		if len(rep.Ready) == 0 {
			fmt.Fprintln(w, "\nNo task is ready: every open task waits for another one, or needs you (see below).")
		}
		if len(rep.Selection.Start) > 0 {
			fmt.Fprintf(w, "\nWould start %d at once (at most %d):\n", len(rep.Selection.Start), rep.Max)
			for _, t := range rep.Selection.Start {
				c := rep.Estimates[t.ID]
				src := "first guess"
				if c.Measured {
					src = "measured"
				}
				rt := rep.Routes[t.ID]
				why := rt.Why
				if rt.Note != "" {
					why += "; " + rt.Note
				}
				fmt.Fprintf(w, "  %s %s: %s (%s), size %s, about %s tokens and %s of the five-hour window (%s)\n",
					t.ID, t.Title, rt.Name, why, orDash(t.Size), humanCount(rt.Tokens), pct(c.FiveHour), src)
			}
		}
		usageWait := false
		for _, t := range rep.Ready {
			if reason, ok := rep.Selection.Waiting[t.ID]; ok {
				fmt.Fprintf(w, "  waits: %s %s (%s, about %s of the five-hour window): %s\n", t.ID, t.Title, rep.Routes[t.ID].Name, pct(rep.Estimates[t.ID].FiveHour), reason)
				usageWait = usageWait || strings.Contains(reason, "usage")
			}
		}
		if len(rep.Selection.Start) == 0 && usageWait {
			reset := rep.Usage.FiveHourResets
			if rep.Usage.SevenDay >= 1-run.ReserveSevenDay-0.01 {
				reset = rep.Usage.SevenDayResets
			}
			at := "the reset"
			if !reset.IsZero() {
				at = "the reset at " + reset.Local().Format("Mon 15:04")
			}
			fmt.Fprintf(w, "\nNothing starts now, so no agent runs out of usage halfway. `seniorkit run --yes` waits for %s and starts then.\n", at)
		}
	}
	if len(rep.Tasks) > 0 {
		fmt.Fprintln(w, "\nTasks:")
		for _, t := range rep.Tasks {
			fmt.Fprintf(w, "  %s %s: %s", t.ID, t.Title, statusText[t.Status])
			if t.ModelName != "" {
				fmt.Fprintf(w, " on %s", t.ModelName)
			}
			if t.Tokens > 0 {
				fmt.Fprintf(w, " [%s tokens", humanCount(t.Tokens))
				if t.Budget > 0 {
					fmt.Fprintf(w, " of about %s", humanCount(t.Budget))
				}
				if t.TokenUse.Reasoning > 0 {
					fmt.Fprintf(w, ", %s reasoning", humanCount(t.TokenUse.Reasoning))
				}
				if t.PeakRAM > 0 {
					fmt.Fprintf(w, ", peak %s RAM", gb(t.PeakRAM))
				}
				fmt.Fprint(w, "]")
			}
			if c := t.Context; c != nil && c.Files > 0 {
				fmt.Fprintf(w, " [code map: %d files, about %s tokens]", c.Files, humanCount(int64(c.Tokens)))
			}
			if t.Message != "" {
				fmt.Fprintf(w, ": %s", t.Message)
			}
			fmt.Fprintln(w)
		}
	}
	return nil
}

// printCodeMap says whether the tasks got context from the code map. The
// size of the code is an estimate from its length, not a measurement, and
// says so.
func printCodeMap(w io.Writer, m *run.MapReport) {
	switch {
	case m == nil:
	case m.Source != "":
		reuse := ""
		if m.Reused > 0 {
			reuse = fmt.Sprintf(", reused %d time(s)", m.Reused)
		}
		fmt.Fprintf(w, "Code map: Graphify %s, %d code files of commit %.7s (about %s tokens of code, estimated from its size); built %d time(s)%s, %d task lookup(s). Each task gets only its own files.\n",
			m.Version, m.Files, m.Commit, humanCount(m.CodeTokens), m.Builds, reuse, m.Lookups)
	case m.Fallback != "":
		fmt.Fprintf(w, "Code map: not used (%s); the agents explore the code themselves.\n", m.Fallback)
	}
}

func printCapacity(w io.Writer, rep *run.Report) {
	c, m := rep.Capacity, rep.Capacity.Machine.Machine
	fmt.Fprintf(w, "Computer: %d cores", m.Cores)
	if m.CPUBusy >= 0 {
		fmt.Fprintf(w, " (%.1f busy)", max(m.CPUBusy, m.Load1))
	}
	if m.TotalRAM > 0 {
		fmt.Fprintf(w, ", %s of %s RAM free", gb(m.AvailRAM), gb(m.TotalRAM))
	}
	if m.Pressure != run.PressureUnknown {
		fmt.Fprintf(w, ", memory pressure %s", m.Pressure)
	}
	if m.FreeDisk > 0 {
		fmt.Fprintf(w, ", %s disk free", gb(m.FreeDisk))
	}
	fmt.Fprintln(w)
	o := c.Machine.Overhead
	src := "first guess"
	if o.Measured > 0 {
		src = fmt.Sprintf("measured on %d agents", o.Measured)
	}
	fmt.Fprintf(w, "Each agent takes about %s RAM and %.1f cores (%s), and %s of disk for its worktree.\n", gb(o.RAM), o.CPU, src, gb(o.Disk))
	ai := fmt.Sprintf("your %s usage allows %d", agentShort(rep.Agent), c.AI)
	if !c.AIKnown {
		ai = fmt.Sprintf("%s did not report your usage, so at most %d", agentLabel(rep.Agent), c.AI)
	}
	machine := fmt.Sprintf("this computer allows %d", c.Machine.Agents)
	if why := limitedText[c.Machine.LimitedBy]; why != "" {
		machine += " (" + why + ")"
	}
	if len(rep.Ready) == 0 && c.Effective == 0 {
		fmt.Fprintf(w, "Agents at once: none now, because no task is ready. %s.\n", upper(machine))
		return
	}
	fmt.Fprintf(w, "Agents at once: %d. %s, %s, at most %d with --max.\n", c.Effective, upper(ai), machine, rep.Max)
}

var sourceText = map[string]string{
	"claude": " (reported by Claude Code)", "codex": " (reported by Codex)", "codex session log": " (from Codex's session log)",
}

var limitedText = map[string]string{
	"memory": "limited by free memory", "memory pressure": "memory pressure is high", "cpu": "limited by CPU",
	"disk": "limited by free disk", "unknown": "some resources cannot be read, so it stays conservative",
}

func gb(b uint64) string { return fmt.Sprintf("%.1f GB", float64(b)/(1<<30)) }

func humanCount(n int64) string {
	switch {
	case n >= 1_000_000:
		return fmt.Sprintf("%.1fM", float64(n)/1e6)
	case n >= 1000:
		return fmt.Sprintf("%.0fk", float64(n)/1e3)
	}
	return fmt.Sprint(n)
}

func upper(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}
