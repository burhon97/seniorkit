//go:build unix

package run

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// calls returns the fake Claude Code's call log lines for one task.
func (f *fixture) calls(t *testing.T, id string) []string {
	t.Helper()
	data, _ := os.ReadFile(filepath.Join(f.state, "calls"))
	var out []string
	for line := range strings.SplitSeq(strings.TrimSpace(string(data)), "\n") {
		if strings.HasPrefix(line, id+" ") {
			out = append(out, line)
		}
	}
	return out
}

func (f *fixture) noModel(t *testing.T, model string) {
	t.Helper()
	data, _ := os.ReadFile(filepath.Join(f.state, "calls"))
	if strings.Contains(string(data), "model="+model+" ") {
		t.Fatalf("%s ran without the user's approval:\n%s", model, data)
	}
}

func taskRun(rep *Report, id string) *TaskRun {
	for _, t := range rep.Tasks {
		if t.ID == id {
			return t
		}
	}
	return nil
}

const mixedTasks = `# Phase 1

- [ ] **T-1** README and docs
  - Depends on: none
  - Size: S
- [ ] **T-2** Stripe checkout with webhooks
  - Depends on: none
  - Size: L
- [ ] **T-3** Booking list
  - Depends on: T-1
  - Size: M
`

// Each task runs on its own model, at the same time, with every subagent
// pinned to it; a task that builds on another gets its summary.
func TestRunRoutesModels(t *testing.T) {
	f := newFixture(t, mixedTasks)
	f.opts.Tier = TierMax5
	rep, err := Preview(context.Background(), f.opts)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Routes["T-1"].Model != ModelLight || rep.Routes["T-2"].Model != ModelDeep || rep.Routes["T-2"].Name != "Opus" || rep.Routes["T-1"].Tokens == 0 {
		t.Fatalf("routes %+v", rep.Routes)
	}
	if len(rep.Selection.Start) != 2 {
		t.Fatalf("T-1 and T-2 should start together: %+v", rep.Selection)
	}
	rep = f.run(t)
	if s := statuses(rep); s["T-1"] != StatusMerged || s["T-2"] != StatusMerged || s["T-3"] != StatusMerged {
		t.Fatalf("statuses %v\n%s", s, f.progress.String())
	}
	want := map[string]string{
		"T-1": "model=haiku fallback= sub=haiku force=1",
		"T-2": "model=opus fallback=sonnet sub=opus force=1",
		"T-3": "model=sonnet fallback=haiku sub=sonnet force=1",
	}
	for id, w := range want {
		if c := f.calls(t, id); len(c) != 1 || !strings.Contains(c[0], w) {
			t.Errorf("%s calls %q, want %q", id, c, w)
		}
	}
	log := f.progress.String()
	if i, j := strings.Index(log, "T-2 Stripe checkout with webhooks: started on Opus"), strings.Index(log, "T-1 README and docs: merged"); i < 0 || j < 0 || i > j {
		t.Errorf("T-1 and T-2 did not run together:\n%s", log)
	}
	prompt, _ := os.ReadFile(filepath.Join(f.state, "prompt-T-3"))
	for _, w := range []string{"/seniorkit:build T-3", "run on Sonnet", "T-1 README and docs: T-1 built.", "NEEDS-MODEL: <deep (Opus)>"} {
		if !strings.Contains(string(prompt), w) {
			t.Errorf("T-3 prompt lacks %q:\n%s", w, prompt)
		}
	}
	if p, _ := os.ReadFile(filepath.Join(f.state, "prompt-T-2")); strings.Contains(string(p), "NEEDS-MODEL") {
		t.Error("a task on the strongest model has nothing to ask for")
	}
	h := LoadHistory(filepath.Join(f.opts.ConfigDir, "run-history.json"))
	if _, measured := h.EstimateTokens("claude", ModelDeep, "L"); !measured {
		t.Error("the tokens a task took were not learned")
	}
	if tr := taskRun(rep, "T-2"); tr.Budget == 0 || tr.Tokens == 0 || tr.ModelName != "Opus" || tr.ModelWhy == "" {
		t.Errorf("T-2 run %+v", tr)
	}
}

// An agent's request for a stronger model waits for the user: nothing runs
// the stronger model before they approve, not even on the next run.
func TestEscalationWaitsForApproval(t *testing.T) {
	f := newFixture(t, threeTasks)
	t.Setenv("FAKE_T_2", "needsmodel")
	rep := f.run(t)
	tr := taskRun(rep, "T-2")
	if tr.Status != StatusModel || tr.Escalation == nil || tr.Escalation.From != ModelLight || tr.Escalation.To != ModelDeep ||
		tr.Escalation.Decision != "" || tr.Escalation.ExtraTokens == 0 {
		t.Fatalf("T-2 %+v %+v\n%s", tr, tr.Escalation, f.progress.String())
	}
	for _, w := range []string{"Haiku → Opus", "scheduling algorithm", "--approve-model T-2", "--reject-model T-2", "--skip T-2"} {
		if !strings.Contains(tr.Message, w) {
			t.Errorf("message lacks %q: %s", w, tr.Message)
		}
	}
	if s := statuses(rep); s["T-1"] != StatusMerged || s["T-3"] != StatusMerged {
		t.Errorf("the other tasks go on: %v", s)
	}
	// Silence is not approval: another run leaves it waiting.
	rep = f.run(t)
	if taskRun(rep, "T-2").Status != StatusModel || len(f.calls(t, "T-2")) != 1 {
		t.Fatalf("restarted without an answer: %v %q", statuses(rep), f.calls(t, "T-2"))
	}
	f.noModel(t, "opus")
	// Approved: it continues its own session on the stronger model.
	f.opts.ModelDecisions = map[string]string{"T-2": ModelApprove}
	rep = f.run(t)
	tr = taskRun(rep, "T-2")
	if tr.Status != StatusMerged {
		t.Fatalf("after approval %v\n%s", statuses(rep), f.progress.String())
	}
	c := f.calls(t, "T-2")
	if len(c) != 2 || !strings.Contains(c[1], "resume=1 model=opus") || !strings.Contains(c[1], "sub=opus force=1") {
		t.Errorf("not resumed on Opus: %q", c)
	}
	// The answer is kept: a finished task is not asked about again.
	f.opts.ModelDecisions = map[string]string{"T-2": ModelApprove}
	if _, err := Run(context.Background(), f.opts); err == nil || !strings.Contains(err.Error(), "not waiting for a model decision") {
		t.Errorf("an answer for a task that did not ask: %v", err)
	}
}

// Declined: the task goes on with its model; asking again blocks it, and
// only the user's approval runs the stronger one.
func TestEscalationRejected(t *testing.T) {
	f := newFixture(t, threeTasks)
	t.Setenv("FAKE_T_1", "needsmodel")
	t.Setenv("FAKE_T_2", "askagain")
	rep := f.run(t)
	if s := statuses(rep); s["T-1"] != StatusModel || s["T-2"] != StatusModel {
		t.Fatalf("statuses %v\n%s", s, f.progress.String())
	}
	f.opts.ModelDecisions = map[string]string{"all": ModelReject}
	rep = f.run(t)
	if s := statuses(rep); s["T-1"] != StatusMerged || s["T-2"] != StatusBlocked || s["T-3"] != StatusMerged {
		t.Fatalf("after rejecting: %v\n%s", s, f.progress.String())
	}
	// T-1 (a plain small page) runs on Sonnet and keeps it.
	if c := f.calls(t, "T-1"); len(c) != 2 || !strings.Contains(c[1], "resume=1 model=sonnet") {
		t.Errorf("T-1 did not continue on Sonnet: %q", c)
	}
	p, _ := os.ReadFile(filepath.Join(f.state, "prompt-T-1"))
	if !strings.Contains(string(p), "declined Opus") {
		t.Errorf("T-1 was not told: %s", p)
	}
	if !strings.Contains(taskRun(rep, "T-2").Message, "which you declined") {
		t.Errorf("blocked message: %s", taskRun(rep, "T-2").Message)
	}
	f.noModel(t, "opus")
	// Rejecting a blocked task again is not an answer; approving is.
	f.opts.ModelDecisions = map[string]string{"T-2": ModelReject}
	if _, err := Run(context.Background(), f.opts); err == nil {
		t.Error("reject on a blocked task must fail")
	}
	f.opts.ModelDecisions = map[string]string{"T-2": ModelApprove}
	rep = f.run(t)
	if taskRun(rep, "T-2").Status != StatusMerged || !strings.Contains(strings.Join(f.calls(t, "T-2"), "\n"), "model=opus") {
		t.Fatalf("after approval: %v %q", statuses(rep), f.calls(t, "T-2"))
	}
}

func TestEscalationSkipAndNever(t *testing.T) {
	f := newFixture(t, threeTasks)
	t.Setenv("FAKE_T_2", "needsmodel")
	f.run(t)
	f.opts.ModelDecisions = map[string]string{"T-2": ModelSkip}
	rep := f.run(t)
	if s := statuses(rep); s["T-2"] != StatusSkipped || len(f.calls(t, "T-2")) != 1 {
		t.Fatalf("skip: %v %q", s, f.calls(t, "T-2"))
	}
	if got := f.git(t, "branch", "--list", "seniorkit/run/T-2"); got == "" {
		t.Error("a skipped task keeps its branch")
	}
	f.opts.ModelDecisions = map[string]string{"T-2": "maybe"}
	if _, err := Run(context.Background(), f.opts); err == nil {
		t.Error("an unknown answer must fail")
	}

	// With upgrades turned off, a request is declined at once and the task
	// continues on its model in the same run.
	g := newFixture(t, threeTasks)
	g.opts.Routing = &Routing{Escalation: "never"}
	rep = g.run(t)
	if s := statuses(rep); s["T-2"] != StatusMerged {
		t.Fatalf("never: %v\n%s", s, g.progress.String())
	}
	if c := g.calls(t, "T-2"); len(c) != 2 || !strings.Contains(c[1], "model=haiku") {
		t.Errorf("never: %q", c)
	}
	g.noModel(t, "opus")
	if p, _ := os.ReadFile(filepath.Join(g.state, "prompt-T-1")); strings.Contains(string(p), "NEEDS-MODEL") {
		t.Error("with upgrades off, agents are not offered one")
	}
}

// An unavailable model falls back to the next cheaper one, never up; a
// temporary service error is retried once.
func TestRunRecoversFromServiceErrors(t *testing.T) {
	plan := strings.Replace(threeTasks, "  - Size: S\n", "  - Size: S\n  - Model: opus\n", 1)
	f := newFixture(t, plan)
	f.opts.Tier = TierMax20
	t.Setenv("FAKE_T_1", "nomodel")
	t.Setenv("FAKE_T_2", "transient")
	rep := f.run(t)
	if s := statuses(rep); s["T-1"] != StatusMerged || s["T-2"] != StatusMerged || s["T-3"] != StatusMerged {
		t.Fatalf("statuses %v\n%s", s, f.progress.String())
	}
	c := f.calls(t, "T-1")
	if len(c) != 2 || !strings.Contains(c[0], "model=opus") || !strings.Contains(c[1], "model=sonnet") {
		t.Errorf("T-1 did not fall back to Sonnet: %q", c)
	}
	if tr := taskRun(rep, "T-1"); tr.Model != ModelStandard || tr.Retries != 1 {
		t.Errorf("T-1 %+v", tr)
	}
	if c := f.calls(t, "T-2"); len(c) != 2 {
		t.Errorf("T-2 was not retried: %q", c)
	}
	if !strings.Contains(f.progress.String(), "a temporary error") {
		t.Errorf("progress:\n%s", f.progress.String())
	}
}

// A task far over its token estimate is stopped and the user decides; on
// "continue" it goes on in its session with a fresh allowance.
func TestTokenBudgetStopsRunaway(t *testing.T) {
	f := newFixture(t, threeTasks)
	t.Setenv("FAKE_T_2", "tokens")
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	start := time.Now()
	rep, err := Run(ctx, f.opts)
	if err != nil {
		t.Fatal(err)
	}
	tr := taskRun(rep, "T-2")
	if tr.Status != StatusDecision || !strings.Contains(tr.Message, "5.0M tokens") || time.Since(start) > 15*time.Second {
		t.Fatalf("T-2 %s %q after %s\n%s", tr.Status, tr.Message, time.Since(start), f.progress.String())
	}
	f.opts.Decisions = map[string]string{"T-2": "continue"}
	rep = f.run(t)
	if tr := taskRun(rep, "T-2"); tr.Status != StatusMerged || tr.BudgetStops != 1 {
		t.Fatalf("after continue: %+v", tr)
	}
}

// With automatic selection off and no rules, every task keeps the default.
func TestRunAutoOff(t *testing.T) {
	f := newFixture(t, mixedTasks)
	off := false
	f.opts.Tier = TierMax20
	f.opts.Routing = &Routing{Auto: &off}
	rep := f.run(t)
	if !strings.Contains(strings.Join(f.calls(t, "T-2"), ""), "model=sonnet") || rep.AutoModel {
		t.Errorf("auto off: %q %v", f.calls(t, "T-2"), rep.AutoModel)
	}
}
