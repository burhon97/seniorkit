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

	"github.com/burhon97/senior-kit/cli/internal/host"
	"github.com/burhon97/senior-kit/cli/internal/run"
	"github.com/burhon97/senior-kit/cli/internal/state"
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
}

func newRunCmd() *cobra.Command {
	var f runFlags
	cmd := &cobra.Command{
		Use:   "run",
		Short: "Build the plan's ready tasks in parallel, as many as your Claude usage limits allow",
		Long: `Reads the task plan in plan/, finds the tasks whose dependencies are done and that do not
conflict (same Area, or a change to the database or dependencies, runs alone), and builds them
at the same time: each in its own git worktree, each by a headless Claude Code session running
/seniorkit:build. Finished tasks are merged one at a time onto your branch as one checkpoint
each, with the project's checks after every merge.

How many run at once follows your Claude plan and the usage left in its five-hour and weekly
windows, which Claude Code reports. SeniorKit learns what a task really costs on your plan and
keeps a reserve free. A task that reaches a limit pauses and continues in the same session after
the reset; with --no-wait the run stops instead. Nothing is pushed.

Without --yes it only shows what it would start (one tiny Claude call checks the usage).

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
	fl.IntVar(&f.max, "max", run.DefaultMax, "the most tasks to run at once")
	fl.StringVar(&f.plan, "plan", "", "your Claude plan, when SeniorKit cannot detect it: "+tierList()+" (remembered)")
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
	// Parallel runs start headless Claude Code sessions; Codex is not wired yet.
	if st, err := state.Load(f.dir); err == nil && len(st.Hosts) > 0 && !slices.Contains(st.Hosts, host.Claude) {
		return &ExitError{Code: ExitFailure, Err: fmt.Errorf("parallel runs need Claude Code for now; this project is set up for Codex only. " +
			"Build one task at a time with $seniorkit-build, or add Claude Code with `seniorkit init --agent both`")}
	}
	opts := run.Options{Dir: f.dir, Max: f.max, Wait: !f.noWait, Decisions: map[string]string{}}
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
	}
	if err != nil {
		if ctx.Err() != nil {
			return &ExitError{Code: ExitFailure, Err: fmt.Errorf("stopped; running tasks are paused and continue on the next `seniorkit run --yes`")}
		}
		return &ExitError{Code: ExitFailure, Err: err}
	}
	return nil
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
}

var statusText = map[run.TaskStatus]string{
	run.StatusRunning: "running", run.StatusPaused: "paused at a usage limit", run.StatusDecision: "needs your decision",
	run.StatusMerged: "done and merged", run.StatusConflict: "not merged (conflict)", run.StatusChecks: "not merged (checks failed)",
	run.StatusFailed: "failed",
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
		fmt.Fprintf(w, "Usage: %s of the five-hour window%s, %s of the week%s\n", pct(u.FiveHour), when(u.FiveHourResets), pct(u.SevenDay), when(u.SevenDayResets))
	} else {
		fmt.Fprintf(w, "Usage: not reported by Claude Code; at most %d tasks run at once\n", rep.Max)
	}
	if mode != "status" {
		printCapacity(w, rep)
	}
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
				fmt.Fprintf(w, "  %s %s (size %s, about %s of the five-hour window, %s)\n", t.ID, t.Title, orDash(t.Size), pct(c.FiveHour), src)
			}
		}
		usageWait := false
		for _, t := range rep.Ready {
			if reason, ok := rep.Selection.Waiting[t.ID]; ok {
				fmt.Fprintf(w, "  waits: %s %s (about %s of the five-hour window): %s\n", t.ID, t.Title, pct(rep.Estimates[t.ID].FiveHour), reason)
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
			if t.Tokens > 0 {
				fmt.Fprintf(w, " [%s tokens", humanCount(t.Tokens))
				if t.PeakRAM > 0 {
					fmt.Fprintf(w, ", peak %s RAM", gb(t.PeakRAM))
				}
				fmt.Fprint(w, "]")
			}
			if t.Message != "" {
				fmt.Fprintf(w, ": %s", t.Message)
			}
			fmt.Fprintln(w)
		}
	}
	return nil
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
	ai := fmt.Sprintf("your Claude usage allows %d", c.AI)
	if !c.AIKnown {
		ai = fmt.Sprintf("Claude Code did not report your usage, so at most %d", c.AI)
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
