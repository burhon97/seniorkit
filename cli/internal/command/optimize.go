package command

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/burhon97/senior-kit/cli/internal/buildinfo"
	"github.com/burhon97/senior-kit/cli/internal/optimize"
)

type optimizeFlags struct {
	dir     string
	asJSON  bool
	measure bool
	compare bool
	suggest bool
	timeout time.Duration
	runs    int
}

// optimizeJSON is what /seniorkit:optimize reads.
type optimizeJSON struct {
	SchemaVersion int              `json:"schemaVersion"`
	Command       string           `json:"command"`
	ToolVersion   string           `json:"toolVersion"`
	Report        *optimize.Report `json:"report,omitempty"`
	// Measured is set by --measure (saved as the baseline) and --compare
	// (the after state); Comparison by --compare.
	Measured   *optimize.Baseline `json:"measured,omitempty"`
	Comparison []optimize.Delta   `json:"comparison,omitempty"`
	Baseline   *optimize.Baseline `json:"baseline,omitempty"`
	// Suggestion is set by --suggest, and left out when there is nothing to suggest.
	Suggestion *optimize.Suggestion `json:"suggestion,omitempty"`
}

func newOptimizeCmd() *cobra.Command {
	var f optimizeFlags
	cmd := &cobra.Command{
		Use:   "optimize [scope...]",
		Short: "Prepare an optimization pass: relevant areas, owners, leads, and before/after measurements",
		Long: `Prepares /seniorkit:optimize. It works out which areas of the project are worth optimizing,
which agents of the project's team own each, and collects deterministic leads (signals) from the
files: Docker images that ship build tools, CI runs without a dependency cache, build tools in
production dependencies, large assets, SELECT * queries, and oversized source files. Leads are
not findings: the agents confirm each one in the code before changing anything.

Scopes (any of them, separated by spaces or commas; default all that apply):
  architecture, performance, frontend, backend, database, build, dependencies, deployment, all

--measure times the project's checks (the same lint, typecheck, and test commands the pre-commit
hook runs) and its production build, measures the build output (JavaScript and CSS shipped,
binaries), counts declared dependencies, and sizes installed ones, then saves that as the
baseline. --compare measures again and compares with the baseline. Go and golangci-lint run with
empty caches each time, like on a CI machine, so a second measurement never times cache hits.
With --runs N each command runs N times and the median counts. A timing is better or worse only
when it moved by more than 10% and 0.2 seconds and, with several runs, every run after is faster
(or slower) than every run before; anything else is reported as noise. Only commands from SeniorKit's
packs and its build table run (a repository picks at most its "build" script), and the
baseline is kept in your cache folder, never in the project. Docker images are not built.

--suggest prints, in a few lines, whether an optimization pass looks worth running and on which
areas, or nothing to do. seniorkit audit shows the same suggestion after its report.

Without --measure or --compare nothing runs: it only reads the project and the machine.

Exit codes: 0 done, 1 error (an unknown scope, or --compare without a baseline).`,
		RunE: func(cmd *cobra.Command, args []string) error { return runOptimize(cmd, f, args) },
	}
	fl := cmd.Flags()
	fl.StringVarP(&f.dir, "dir", "C", ".", "project root")
	fl.BoolVar(&f.asJSON, "json", false, "print JSON")
	fl.BoolVar(&f.measure, "measure", false, "time the checks and the build, measure output and dependencies, and save it as the baseline")
	fl.BoolVar(&f.compare, "compare", false, "measure again and compare with the saved baseline")
	fl.IntVar(&f.runs, "runs", 1, fmt.Sprintf("time each command this many times and keep the median (at most %d); use 3 or more when a time is what you optimize", optimize.MaxRuns))
	fl.DurationVar(&f.timeout, "timeout", optimize.DefaultMeasureTimeout, "the most time all measured commands may take together")
	fl.BoolVar(&f.suggest, "suggest", false, "only say whether an optimization pass looks worth running, and on what")
	cmd.MarkFlagsMutuallyExclusive("measure", "compare", "suggest")
	return cmd
}

func runOptimize(cmd *cobra.Command, f optimizeFlags, args []string) error {
	scope, err := optimize.ParseScope(args)
	if err != nil {
		return &ExitError{Code: ExitFailure, Err: err}
	}
	ctx := cmd.Context()
	if ctx == nil {
		ctx = context.Background()
	}
	res := optimizeJSON{SchemaVersion: 1, Command: "optimize", ToolVersion: buildinfo.Version}
	if f.suggest {
		if len(args) > 0 {
			return &ExitError{Code: ExitFailure, Err: errors.New("--suggest looks at every area: drop the scope")}
		}
		r, err := optimize.Analyze(ctx, f.dir, nil)
		if err != nil {
			return &ExitError{Code: ExitFailure, Err: err}
		}
		res.Suggestion = optimize.Suggest(r)
		out := cmd.OutOrStdout()
		if f.asJSON {
			enc := json.NewEncoder(out)
			enc.SetIndent("", "  ")
			return enc.Encode(res)
		}
		if res.Suggestion == nil {
			fmt.Fprintln(out, "Optimization: no leads found, nothing to suggest.")
		}
		res.Suggestion.Write(out)
		return nil
	}
	switch {
	case f.measure:
		b, err := optimize.Measure(ctx, f.dir, optimize.MeasureOptions{Timeout: f.timeout, Runs: f.runs})
		if err != nil {
			return &ExitError{Code: ExitFailure, Err: err}
		}
		if err := optimize.SaveBaseline(b); err != nil {
			return &ExitError{Code: ExitFailure, Err: fmt.Errorf("save the baseline: %w", err)}
		}
		res.Measured = b
	case f.compare:
		before, err := optimize.LoadBaseline(f.dir)
		if err != nil {
			return &ExitError{Code: ExitFailure, Err: err}
		}
		if before == nil {
			return &ExitError{Code: ExitFailure, Err: errors.New("no baseline for this project: run `seniorkit optimize --measure` before changing anything")}
		}
		after, err := optimize.Measure(ctx, f.dir, optimize.MeasureOptions{Timeout: f.timeout, Runs: f.runs})
		if err != nil {
			return &ExitError{Code: ExitFailure, Err: err}
		}
		res.Baseline, res.Measured, res.Comparison = before, after, optimize.Compare(before, after)
	default:
		r, err := optimize.Analyze(ctx, f.dir, scope)
		if err != nil {
			return &ExitError{Code: ExitFailure, Err: err}
		}
		res.Report = r
	}
	out := cmd.OutOrStdout()
	if f.asJSON {
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		return enc.Encode(res)
	}
	switch {
	case res.Report != nil:
		printOptimizeReport(out, res.Report)
	case res.Comparison != nil:
		printComparison(out, res.Baseline, res.Measured, res.Comparison)
	default:
		printMeasured(out, res.Measured)
	}
	return nil
}

func printOptimizeReport(w io.Writer, r *optimize.Report) {
	fmt.Fprintf(w, "Stack: %s\n", strings.Join(r.Stack, ", "))
	for _, a := range r.Areas {
		mark := "-"
		if a.Selected {
			mark = "+"
		}
		fmt.Fprintf(w, "%s %-13s %s\n", mark, a.Area, a.Why)
		if !a.Selected {
			continue
		}
		if len(a.Owners) > 0 {
			fmt.Fprintf(w, "    owners: %s; reviewers: %s\n", strings.Join(a.Owners, ", "), strings.Join(a.Reviewers, ", "))
		}
		for _, s := range a.Signals {
			loc := s.File
			if s.Line > 0 {
				loc = fmt.Sprintf("%s:%d", s.File, s.Line)
			}
			fmt.Fprintf(w, "    %s %s: %s\n", s.ID, loc, s.Detail)
		}
		if a.More > 0 {
			fmt.Fprintf(w, "    ... and %d more left out to keep this short\n", a.More)
		}
	}
	fmt.Fprintf(w, "Checks: %s\n", orNone(r.Checks))
	fmt.Fprintf(w, "Builds: %s\n", orNone(r.Builds))
	size := ""
	if r.Small {
		size = ", small: analyzed in one session"
	}
	fmt.Fprintf(w, "Code: %d lines%s\n", r.CodeLines, size)
	fmt.Fprintf(w, "Agents at once: %d (limited by %s)\n", r.ParallelAgents, r.LimitedBy)
	if r.Baseline != nil {
		fmt.Fprintf(w, "Baseline: %d metrics at %s (commit %s)\n", r.Baseline.Metrics, r.Baseline.At, r.Baseline.Commit)
	}
	for _, n := range r.Notes {
		fmt.Fprintf(w, "Note: %s\n", n)
	}
}

func orNone(s []string) string {
	if len(s) == 0 {
		return "none"
	}
	return strings.Join(s, "; ")
}

func formatMetric(kind string, v float64) string {
	switch kind {
	case optimize.KindDuration:
		return fmt.Sprintf("%.2fs", v)
	case optimize.KindSize:
		switch {
		case v >= 1<<20:
			return fmt.Sprintf("%.2f MB", v/(1<<20))
		case v >= 1<<10:
			return fmt.Sprintf("%.1f KB", v/(1<<10))
		}
		return fmt.Sprintf("%.0f B", v)
	}
	return fmt.Sprintf("%.0f", v)
}

func printMeasured(w io.Writer, b *optimize.Baseline) {
	fmt.Fprintf(w, "Baseline saved (commit %s", b.Commit)
	if b.Dirty {
		fmt.Fprint(w, ", with uncommitted changes")
	}
	fmt.Fprintln(w, "):")
	for _, m := range b.Metrics {
		note := ""
		if m.Note != "" {
			note = " (" + m.Note + ")"
		}
		if m.Runs > 1 {
			note += fmt.Sprintf(" (median of %d, %.2f-%.2fs)", m.Runs, m.Min, m.Max)
		}
		fmt.Fprintf(w, "  %-60s %s%s\n", m.Name, formatMetric(m.Kind, m.Value), note)
	}
	for _, n := range b.Notes {
		fmt.Fprintf(w, "Note: %s\n", n)
	}
}

func printComparison(w io.Writer, before, after *optimize.Baseline, ds []optimize.Delta) {
	dirty := ""
	if after.Dirty {
		dirty = " with uncommitted changes"
	}
	fmt.Fprintf(w, "Before: commit %s at %s; after: commit %s%s\n", before.Commit, before.At.Format("2006-01-02 15:04"), after.Commit, dirty)
	for _, d := range ds {
		switch d.Verdict {
		case "new":
			fmt.Fprintf(w, "  %-60s new: %s\n", d.Name, formatMetric(d.Kind, d.After))
		case "removed":
			fmt.Fprintf(w, "  %-60s removed (was %s)\n", d.Name, formatMetric(d.Kind, d.Before))
		default:
			fmt.Fprintf(w, "  %-60s %s -> %s (%+.1f%%, %s)\n", d.Name, formatMetric(d.Kind, d.Before), formatMetric(d.Kind, d.After), d.Change*100, d.Verdict)
		}
	}
	for _, n := range after.Notes {
		fmt.Fprintf(w, "Note: %s\n", n)
	}
}
