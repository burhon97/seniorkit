package run

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func routing(t *testing.T, r Routing) Routing {
	t.Helper()
	if err := r.normalize(); err != nil {
		t.Fatal(err)
	}
	return r
}

func task(title, size, body string) Task {
	tasks := parsePlan("- [ ] **T-1** "+title+"\n  - Size: "+size+"\n"+body, "plan/01.md")
	return tasks[0]
}

func TestRouteTaskPicksCheapestCapable(t *testing.T) {
	cfg := routing(t, Routing{})
	for _, c := range []struct {
		name string
		task Task
		want ModelTier
	}{
		{"simple docs", task("Update the README and FAQ", "S", ""), ModelLight},
		{"small static page", task("About page", "S", ""), ModelLight},
		{"standard feature", task("Booking list page", "M", "  - Done when: the list shows bookings\n"), ModelStandard},
		{"bug fix", task("Fix the date shown on bookings", "S", "  - Why: users see yesterday\n"), ModelStandard},
		{"tests", task("Unit tests for the booking form", "S", ""), ModelStandard},
		{"security, money", task("Stripe checkout with webhooks", "L", ""), ModelDeep},
		{"architecture", task("Refactor the architecture of the sync engine", "M", ""), ModelDeep},
		{"schema change", task("Booking table", "M", "  - Done when: the database schema has bookings and roles\n"), ModelDeep},
		{"auth alone stays standard", task("Login page", "M", "  - Done when: auth works\n"), ModelStandard},
	} {
		if got := routeTask(c.task, "", cfg); got.Model != c.want {
			t.Errorf("%s: %s (%s), want %s", c.name, got.Model, got.Why, c.want)
		}
	}
}

func TestRouteTaskOrder(t *testing.T) {
	planned := task("About page", "S", "  - Model: opus (the copy is legal text)\n")
	if planned.Model != ModelDeep {
		t.Fatalf("Model line not read: %+v", planned)
	}
	cfg := routing(t, Routing{})
	if r := routeTask(planned, "", cfg); r.Model != ModelDeep || r.Source != "plan" {
		t.Errorf("the plan's model: %+v", r)
	}
	// The cap holds for everything SeniorKit picks itself.
	capped := routing(t, Routing{Max: "sonnet"})
	if r := routeTask(planned, "", capped); r.Model != ModelStandard || !strings.Contains(r.Why, "capped") {
		t.Errorf("not capped: %+v", r)
	}
	if r := routeTask(task("Stripe checkout", "L", ""), "", capped); r.Model != ModelStandard {
		t.Errorf("auto pick not capped: %+v", r)
	}
	// --model is the user's own choice, so it may go above the cap.
	if r := routeTask(planned, ModelDeep, capped); r.Model != ModelDeep || r.Source != "flag" {
		t.Errorf("--model: %+v", r)
	}
	// Rules come before the guess, and apply with automatic selection off.
	off := false
	ruled := routing(t, Routing{Auto: &off, Rules: []Rule{{Match: `\bemails?\b`, Model: "haiku"}}})
	if r := routeTask(task("Welcome email", "L", ""), "", ruled); r.Model != ModelLight || r.Source != "rule" {
		t.Errorf("rule: %+v", r)
	}
	if r := routeTask(planned, "", ruled); r.Model != ModelStandard || r.Source != "default" {
		t.Errorf("auto off must use the default, not the plan: %+v", r)
	}
}

func TestLoadRouting(t *testing.T) {
	dir := t.TempDir()
	r, err := LoadRouting(dir)
	if err != nil || r.Default != ModelStandard || r.Max != ModelDeep || r.Escalation != "ask" || !r.AutoOn() || r.TokenBudgetFactor != 3 {
		t.Fatalf("defaults: %+v %v", r, err)
	}
	if err := os.MkdirAll(filepath.Join(dir, ".seniorkit"), 0o755); err != nil {
		t.Fatal(err)
	}
	for body, want := range map[string]string{
		`{"escalation":"auto"}`:                          "never upgrades a model without you",
		`{"max":"fable"}`:                                "use light, standard, or deep",
		`{"rules":[{"match":"(","model":"opus"}]}`:       "rule 1",
		`{"rules":[{"match":"x"}]}`:                      "needs a model",
		`{"codex":{"effortUpgrade":"always"}}`:           "use ask or auto",
		`{"codex":{"tiers":{"deep":{"effort":"huge"}}}}`: "codex.tiers.deep.effort",
		`{`: RoutingPath,
	} {
		if err := os.WriteFile(filepath.Join(dir, RoutingPath), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadRouting(dir); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", body, err, want)
		}
	}
	body := `{"claude":{"deep":"claude-opus-5-5"},"codex":{"tiers":{"opus":{"model":"gpt-x","effort":"xhigh"}}},"maxParallel":3}`
	if err := os.WriteFile(filepath.Join(dir, RoutingPath), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	r, err = LoadRouting(dir)
	if err != nil {
		t.Fatal(err)
	}
	if r.ModelName("claude", ModelDeep) != "claude-opus-5-5" || r.ModelName("claude", ModelLight) != "Haiku" ||
		r.ModelName("codex", ModelDeep) != "gpt-x (xhigh reasoning)" || r.ModelName("codex", ModelStandard) != "your Codex model (medium reasoning)" {
		t.Errorf("names: %q %q %q", r.ModelName("claude", ModelDeep), r.ModelName("codex", ModelDeep), r.ModelName("codex", ModelStandard))
	}
}

func TestModelArgs(t *testing.T) {
	cfg := routing(t, Routing{})
	args, env := claudeModelArgs(SessionSpec{Model: ModelDeep, Routing: cfg})
	if strings.Join(args, " ") != "--model opus --fallback-model sonnet" {
		t.Errorf("claude args %q", args)
	}
	// Every subagent is pinned to the session's model, so none runs a
	// stronger one without the user.
	if strings.Join(env, " ") != "CLAUDE_CODE_SUBAGENT_MODEL=opus CLAUDE_CODE_SUBAGENT_MODEL_FORCE=1" {
		t.Errorf("claude env %q", env)
	}
	if args, _ := claudeModelArgs(SessionSpec{Model: ModelLight, Routing: cfg}); strings.Join(args, " ") != "--model haiku" {
		t.Errorf("the cheapest model has no fallback: %q", args)
	}
	if args, env := claudeModelArgs(SessionSpec{}); args != nil || env != nil {
		t.Error("no tier keeps the user's model")
	}
	got := strings.Join(Codex{}.args(SessionSpec{Prompt: "p", Resume: "th", Model: ModelDeep, Routing: cfg}), " ")
	if !strings.Contains(got, `-c model_reasoning_effort="high" -c agents.default_subagent_reasoning_effort="high" resume th p`) || strings.Contains(got, "--model") {
		t.Errorf("codex args %q", got)
	}
}

func TestNeedsModel(t *testing.T) {
	for text, want := range map[string]ModelTier{
		"Tried.\nNEEDS-MODEL: opus: the design is hard": ModelDeep,
		"NEEDS-MODEL: sonnet - tests keep failing":      ModelStandard,
		"NEEDS-MODEL: high: deeper reasoning":           ModelDeep,
	} {
		if got, reason, ok := needsModel(text); !ok || got != want || reason == "" {
			t.Errorf("%q: %s %q %v", text, got, reason, ok)
		}
	}
	if _, _, ok := needsModel("NEEDS-MODEL: gpt9: x"); ok {
		t.Error("an unknown model is not a request")
	}
	if _, _, ok := needsModel("All done."); ok {
		t.Error("no request")
	}
}

func TestFailureKind(t *testing.T) {
	for text, want := range map[string]string{
		"API Error: 529 Overloaded":                       "transient",
		"fetch failed: ECONNRESET":                        "transient",
		"the model claude-opus is not available for you":  "model",
		"Invalid model: claude-x":                         "model",
		"the tests fail: expected 3 bookings, got 2":      "task",
		"it saved work but did not tick the task, so ...": "task",
		"error: context_length_exceeded":                  "context",
		"sandbox: operation not permitted":                "sandbox",
	} {
		if got := failureKind(text); got != want {
			t.Errorf("%q: %s, want %s", text, got, want)
		}
	}
}

func TestEstimatesFollowTheModel(t *testing.T) {
	h := LoadHistory(filepath.Join(t.TempDir(), "h.json"))
	light, std, deep := h.EstimateModel("claude", TierPro, "M", ModelLight), h.EstimateModel("claude", TierPro, "M", ModelStandard), h.EstimateModel("claude", TierPro, "M", ModelDeep)
	if !(light.FiveHour < std.FiveHour && std.FiveHour < deep.FiveHour) || std != h.Estimate(TierPro, "M") {
		t.Errorf("weights: %v %v %v", light, std, deep)
	}
	h.RecordModel(TierPro, "M", ModelDeep, Cost{FiveHour: 0.1, SevenDay: 0.01})
	if got := h.EstimateModel("claude", TierPro, "M", ModelDeep); !got.Measured || got.FiveHour > 0.13 {
		t.Errorf("measured: %+v", got)
	}
	if tok, measured := h.EstimateTokens("claude", ModelStandard, "L"); measured || tok != tokenGuess["L"] {
		t.Errorf("guess %d", tok)
	}
	h.RecordTokens("claude", ModelStandard, "L", 2_000_000)
	h.RecordTokens("claude", ModelStandard, "L", 1_000_000)
	if tok, measured := h.EstimateTokens("claude", ModelStandard, "L"); !measured || tok != 1_500_000 {
		t.Errorf("measured tokens %d", tok)
	}
	// With little usage left, the cheap task starts and the deep one waits.
	tasks := []Task{task("README", "M", ""), {ID: "T-2", Title: "Stripe checkout", Size: "M", num: 2}}
	est := func(t Task) Cost {
		if t.ID == "T-2" {
			return h.EstimateModel("claude", TierPro, "M", ModelDeep)
		}
		return h.EstimateModel("claude", TierPro, "M", ModelLight)
	}
	h.Costs = map[string][]Cost{}
	sel := Select(tasks, nil, Cost{}, Usage{Known: true, FiveHour: 0.6}, est, Limit{Max: 4})
	if len(sel.Start) != 1 || sel.Start[0].ID != "T-1" || !strings.Contains(sel.Waiting["T-2"], "usage") {
		t.Errorf("selection %+v", sel)
	}
}
