package run

import (
	"strings"
	"testing"
	"time"
)

func testCodexInfo() *CodexInfo {
	return &CodexInfo{Models: []CodexModelInfo{
		{ID: "gpt-std", Model: "gpt-std", IsDefault: true, DefaultEffort: "medium", Efforts: []string{"low", "medium", "high"}},
		{ID: "gpt-std-mini", Model: "gpt-std-mini", DefaultEffort: "medium", Efforts: []string{"low", "medium"}},
	}}
}

func TestChooseCodex(t *testing.T) {
	info := testCodexInfo()
	cfg := routing(t, Routing{})
	for tier, want := range map[ModelTier]CodexChoice{
		ModelLight:    {Model: "gpt-std-mini", Effort: "low"},
		ModelStandard: {Model: "gpt-std", Effort: "medium"},
		ModelDeep:     {Model: "gpt-std", Effort: "high"},
	} {
		if got := chooseCodex(tier, cfg, info); got != want {
			t.Errorf("%s: %+v, want %+v", tier, got, want)
		}
	}
	off := false
	if got := chooseCodex(ModelLight, routing(t, Routing{CodexCfg: CodexConfig{AutoModel: &off}}), info); got.Model != "gpt-std" || got.Effort != "low" {
		t.Errorf("autoModel off: %+v", got)
	}
	if got := chooseCodex(ModelDeep, routing(t, Routing{CodexCfg: CodexConfig{AutoEffort: &off}}), info); got.Effort != "medium" {
		t.Errorf("autoEffort off uses the model's default: %+v", got)
	}
	// An effort the model does not support becomes the nearest weaker one.
	got := chooseCodex(ModelDeep, routing(t, Routing{CodexCfg: CodexConfig{Tiers: map[ModelTier]CodexModel{"deep": {Effort: "xhigh"}}}}), info)
	if got.Effort != "high" || !strings.Contains(got.Note, "does not support xhigh") {
		t.Errorf("unsupported effort: %+v", got)
	}
	// Nothing weaker: the weakest it has.
	strong := &CodexInfo{Models: []CodexModelInfo{{Model: "gpt-big", IsDefault: true, Efforts: []string{"medium", "high"}}}}
	if got := chooseCodex(ModelLight, cfg, strong); got.Model != "gpt-big" || got.Effort != "medium" {
		t.Errorf("no low effort: %+v", got)
	}
	// A model the account does not offer is never launched.
	got = chooseCodex(ModelStandard, routing(t, Routing{CodexCfg: CodexConfig{Model: "gpt-gone"}}), info)
	if got.Model != "gpt-std" || !strings.Contains(got.Note, "gpt-gone is not available") {
		t.Errorf("unavailable model: %+v", got)
	}
	if got := chooseCodex(ModelStandard, routing(t, Routing{CodexCfg: CodexConfig{Model: "gpt-std-mini"}}), info); got.Model != "gpt-std-mini" {
		t.Errorf("preferred model: %+v", got)
	}
	// Without discovery: Codex's own model, with the tier's effort.
	if got := chooseCodex(ModelLight, cfg, nil); got.Model != "" || got.Effort != "low" {
		t.Errorf("no discovery: %+v", got)
	}
}

func TestCodexAllowed(t *testing.T) {
	info, cfg := testCodexInfo(), routing(t, Routing{})
	for _, c := range []struct {
		model, effort string
		ceiling       ModelTier
		want          bool
	}{
		{"gpt-std-mini", "low", ModelLight, true},
		{"gpt-std-mini", "medium", ModelLight, false},
		{"gpt-std", "low", ModelLight, false},
		{"gpt-std", "medium", ModelStandard, true},
		{"gpt-std", "high", ModelStandard, false},
		{"gpt-std", "high", ModelDeep, true},
		{"gpt-other", "low", ModelDeep, false},
	} {
		if got := codexAllowed(c.model, c.effort, c.ceiling, cfg, info); got != c.want {
			t.Errorf("%s %s under %s: %v", c.model, c.effort, c.ceiling, got)
		}
	}
}

func TestParseModelList(t *testing.T) {
	var res any = map[string]any{
		"data": []any{
			map[string]any{"id": "a", "model": "gpt-a", "isDefault": true, "defaultReasoningEffort": "medium",
				"supportedReasoningEfforts": []any{map[string]any{"reasoningEffort": "low"}, "high"}},
			map[string]any{"id": "b", "model": "gpt-b", "upgrade": "gpt-a"},
			map[string]any{"id": "h", "model": "gpt-h", "hidden": true},
		},
		"nextCursor": "page2",
	}
	models, next := parseModelList(res)
	if len(models) != 2 || next != "page2" || !models[0].IsDefault || strings.Join(models[0].Efforts, ",") != "low,high" || !models[1].Superseded {
		t.Errorf("models %+v next %v", models, next)
	}
	if lightModel(append(models, CodexModelInfo{Model: "gpt-b-mini"})) != "gpt-b-mini" {
		t.Error("a mini model is the light one")
	}
	if lightModel(models) != "" {
		t.Error("no small model by name: none")
	}
}

func TestParseRateSnapshot(t *testing.T) {
	now := time.Now()
	for name, res := range map[string]any{
		"app server": map[string]any{"rateLimits": map[string]any{
			"primary":   map[string]any{"usedPercent": 40.0, "windowDurationMins": 300.0, "resetsAt": 4102444800.0},
			"secondary": map[string]any{"usedPercent": 20.0, "windowDurationMins": 10080.0, "resetsAt": 4102444800000.0}}},
		"snake case": map[string]any{
			"primary":   map[string]any{"used_percent": 40.0, "window_minutes": 300.0, "resets_at": 4102444800.0},
			"secondary": map[string]any{"used_percent": 20.0, "window_minutes": 10080.0}},
	} {
		u, ok := parseRateSnapshot(res, now)
		if !ok || u.FiveHour != 0.4 || u.SevenDay != 0.2 || u.FiveHourResets.Year() != 2100 {
			t.Errorf("%s: %+v %v", name, u, ok)
		}
		if name == "app server" && u.SevenDayResets.Year() != 2100 {
			t.Errorf("milliseconds not read: %v", u.SevenDayResets)
		}
	}
	if _, ok := parseRateSnapshot(map[string]any{"rateLimits": map[string]any{}}, now); ok {
		t.Error("no windows: unknown, never a guess")
	}
}
