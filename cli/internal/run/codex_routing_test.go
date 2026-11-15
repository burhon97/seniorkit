//go:build unix

package run

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCodexDiscover(t *testing.T) {
	f := newCodexFixture(t, threeTasks)
	c := f.opts.Agent.(Codex)
	info, err := c.Discover(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(info.Models) != 2 || info.Models[0].Model != "gpt-std" || !info.Models[0].IsDefault || len(info.Models[1].Efforts) != 2 {
		t.Errorf("models %+v (the hidden one must be left out)", info.Models)
	}
	if !info.UsageOK || info.Usage.FiveHour != 0.1 || info.Usage.Source != "codex" || info.Plan != "plus" {
		t.Errorf("usage %+v plan %q", info.Usage, info.Plan)
	}
	calls, _ := os.ReadFile(filepath.Join(f.state, "appserver"))
	if got := strings.Fields(string(calls)); strings.Join(got, " ") != "initialize model/list account/rateLimits/read account/read" {
		t.Errorf("app server calls %q", got)
	}
	t.Setenv("FAKE_NO_APPSERVER", "1")
	if _, err := c.Discover(context.Background()); err == nil {
		t.Error("an old Codex without the app server must report it")
	}
}

// Each task runs on a discovered model and a supported effort, at the same
// time; the agents it spawns default to the same.
func TestCodexRunRoutesModelsAndEffort(t *testing.T) {
	f := newCodexFixture(t, mixedTasks)
	f.opts.Tier = TierCodexPro
	rep := f.run(t)
	if s := statuses(rep); s["T-1"] != StatusMerged || s["T-2"] != StatusMerged || s["T-3"] != StatusMerged {
		t.Fatalf("statuses %v\n%s", s, f.progress.String())
	}
	for id, want := range map[string]string{
		"T-1": "model=gpt-std-mini effort=low sub=gpt-std-mini",
		"T-2": "model=gpt-std effort=high sub=gpt-std",
		"T-3": "model=gpt-std effort=medium sub=gpt-std",
	} {
		if c := f.calls(t, id); len(c) != 1 || !strings.Contains(c[0], want) {
			t.Errorf("%s calls %q, want %q", id, c, want)
		}
	}
	if len(rep.Models) != 2 || rep.Usage.Source == "" || rep.TierSource != "flag" {
		t.Errorf("report models %d usage %+v plan %s", len(rep.Models), rep.Usage, rep.TierSource)
	}
	tr := taskRun(rep, "T-2")
	if tr.ModelID != "gpt-std" || tr.Effort != "high" || tr.TokenUse.Reasoning != 120 || tr.TokenUse.CachedInput != 200 {
		t.Errorf("T-2 %+v", tr)
	}
	if !strings.Contains(f.progress.String(), "started on gpt-std (high reasoning)") {
		t.Errorf("progress:\n%s", f.progress.String())
	}
}

// A request for a stronger Codex model waits for the user, and a spawned
// agent that picks one by itself stops the task.
func TestCodexEscalationNeedsApproval(t *testing.T) {
	f := newCodexFixture(t, threeTasks)
	t.Setenv("FAKE_T_2", "needsmodel")
	t.Setenv("FAKE_T_1", "rogue")
	rep := f.run(t)
	tr := taskRun(rep, "T-2")
	e := tr.Escalation
	if tr.Status != StatusModel || e == nil || e.FromModel != "gpt-std-mini" || e.FromEffort != "low" || e.ToModel != "gpt-std" || e.ToEffort != "high" || e.Decision != "" {
		t.Fatalf("T-2 %s %+v\n%s", tr.Status, e, f.progress.String())
	}
	// T-1 (on gpt-std medium) had an agent start gpt-std high by itself.
	t1 := taskRun(rep, "T-1")
	if t1.Status != StatusModel || t1.Escalation == nil || t1.Escalation.To != ModelDeep || !strings.Contains(t1.Message, "by itself") {
		t.Fatalf("T-1 %s %q\n%s", t1.Status, t1.Message, f.progress.String())
	}
	for _, id := range []string{"T-1", "T-2"} {
		if c := f.calls(t, id); len(c) != 1 {
			t.Errorf("%s restarted without approval: %q", id, c)
		}
	}
	f.opts.ModelDecisions = map[string]string{"T-2": ModelApprove, "T-1": ModelReject}
	rep = f.run(t)
	if s := statuses(rep); s["T-1"] != StatusMerged || s["T-2"] != StatusMerged {
		t.Fatalf("after the answers %v\n%s", s, f.progress.String())
	}
	if c := f.calls(t, "T-2"); len(c) != 2 || !strings.Contains(c[1], "resume=th-T-2") || !strings.Contains(c[1], "model=gpt-std effort=high") {
		t.Errorf("T-2 not resumed on the approved model: %q", c)
	}
	if c := f.calls(t, "T-1"); len(c) != 2 || !strings.Contains(c[1], "model=gpt-std effort=medium") {
		t.Errorf("T-1 not kept on its model: %q", c)
	}
}

// With codex.effortUpgrade "auto", more reasoning on the same model goes
// on without asking; a different model would still ask.
func TestCodexEffortUpgradeAuto(t *testing.T) {
	f := newCodexFixture(t, threeTasks)
	off := false
	f.opts.Routing = &Routing{CodexCfg: CodexConfig{EffortUpgrade: "auto", AutoModel: &off}}
	t.Setenv("FAKE_T_2", "needsmodel")
	rep := f.run(t)
	if s := statuses(rep); s["T-2"] != StatusMerged {
		t.Fatalf("statuses %v\n%s", s, f.progress.String())
	}
	if c := f.calls(t, "T-2"); len(c) != 2 || !strings.Contains(c[0], "model=gpt-std effort=low") || !strings.Contains(c[1], "model=gpt-std effort=high") {
		t.Errorf("T-2 calls %q", c)
	}
}

// Without usage from Codex the run says so and stays conservative; models
// are still discovered.
func TestCodexUsageUnavailable(t *testing.T) {
	f := newCodexFixture(t, threeTasks)
	t.Setenv("FAKE_NO_USAGE", "1")
	f.opts.Max = 4
	rep, err := Preview(context.Background(), f.opts)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Usage.Known || rep.Capacity.AIKnown || rep.Capacity.Effective > 2 || len(rep.Models) != 2 {
		t.Errorf("usage %+v capacity %+v models %d", rep.Usage, rep.Capacity, len(rep.Models))
	}
	// An old Codex without the app server: the session log, and no --model.
	g := newCodexFixture(t, threeTasks)
	t.Setenv("FAKE_NO_USAGE", "")
	t.Setenv("FAKE_NO_APPSERVER", "1")
	rep = g.run(t)
	if s := statuses(rep); s["T-1"] != StatusMerged || rep.Usage.Source != "codex session log" || len(rep.Models) != 0 {
		t.Fatalf("fallback %v %+v", s, rep.Usage)
	}
	if c := g.calls(t, "T-1"); !strings.Contains(c[0], "model= effort=medium") {
		t.Errorf("without discovery: %q", c)
	}
}
