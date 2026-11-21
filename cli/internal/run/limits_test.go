package run

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDetectTier(t *testing.T) {
	t.Setenv("ANTHROPIC_API_KEY", "")
	cases := []struct {
		json string
		want Tier
	}{
		{`{"oauthAccount":{"userRateLimitTier":"default_claude_max_20x","organizationType":"claude_max"}}`, TierMax20},
		{`{"oauthAccount":{"userRateLimitTier":"default_claude_max_5x"}}`, TierMax5},
		{`{"oauthAccount":{"userRateLimitTier":"default_raven","organizationType":"claude_team","seatTier":"team_standard"}}`, TierTeam},
		{`{"oauthAccount":{"organizationType":"claude_team","seatTier":"team_premium"}}`, TierTeamPremium},
		{`{"oauthAccount":{"organizationType":"claude_enterprise"}}`, TierEnterprise},
		{`{"oauthAccount":{"organizationType":"claude_pro"}}`, TierPro},
		{`{"oauthAccount":{"userRateLimitTier":"default_raven"}}`, TierUnknown},
		{`{}`, TierUnknown},
		{`not json`, TierUnknown},
	}
	for _, c := range cases {
		home := t.TempDir()
		if err := os.WriteFile(filepath.Join(home, ".claude.json"), []byte(c.json), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := DetectTier(home); got != c.want {
			t.Errorf("%s: got %s, want %s", c.json, got, c.want)
		}
	}
	if DetectTier(t.TempDir()) != TierUnknown {
		t.Error("no config must be unknown")
	}
	t.Setenv("ANTHROPIC_API_KEY", "x")
	if DetectTier(t.TempDir()) != TierAPI {
		t.Error("an API key means API billing")
	}
}

func TestEstimateLearnsFromHistory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "h.json")
	h := LoadHistory(path)
	prior := h.Estimate(TierPro, "M")
	if prior.Measured || prior.FiveHour != 0.5 {
		t.Fatalf("prior %+v", prior)
	}
	if max20 := h.Estimate(TierMax20, "M"); max20.FiveHour >= prior.FiveHour/10 {
		t.Errorf("Max 20x must guess a far smaller share: %+v", max20)
	}
	for _, f := range []float64{0.10, 0.20, 0.30, 0.40, 0.50, 0.60} {
		h.Record(TierPro, "M", Cost{FiveHour: f, SevenDay: f / 10})
	}
	h.Record(TierPro, "M", Cost{}) // nothing measured: ignored
	if err := h.Save(path); err != nil {
		t.Fatal(err)
	}
	got := LoadHistory(path).Estimate(TierPro, "M")
	// The last five (0.2..0.6) average 0.4, plus 20%.
	if !got.Measured || got.FiveHour < 0.479 || got.FiveHour > 0.481 {
		t.Fatalf("learned %+v, want about 0.48", got)
	}
	if LoadHistory(path).Estimate(TierPro, "S").Measured {
		t.Error("another size must still use the prior")
	}
}

func TestSelect(t *testing.T) {
	cost := map[string]Cost{"S": {FiveHour: 0.2, SevenDay: 0.02}, "L": {FiveHour: 0.9, SevenDay: 0.1}}
	est := func(t Task) Cost { return cost[t.Size] }
	ids := func(s Selection) (out []string) {
		for _, t := range s.Start {
			out = append(out, t.ID)
		}
		return out
	}
	tasks := []Task{{ID: "T-1", Size: "S"}, {ID: "T-2", Size: "S"}, {ID: "T-3", Size: "S"}, {ID: "T-4", Size: "S"}}
	fresh := Usage{Known: true, FiveHour: 0.1, SevenDay: 0.2, At: time.Now()}

	// 0.1 used + 0.2 each, under 0.9: four fit, but max is 3.
	if got := ids(Select(tasks, nil, Cost{}, fresh, est, Limit{Max: 3})); len(got) != 3 {
		t.Errorf("max 3: got %v", got)
	}
	// 0.5 used: only two fit under the 10% reserve.
	half := fresh
	half.FiveHour = 0.5
	if got := ids(Select(tasks, nil, Cost{}, half, est, Limit{Max: 4})); len(got) != 2 {
		t.Errorf("half used: got %v", got)
	}
	// Tasks already running count against the room left.
	if got := ids(Select(tasks[1:], tasks[:1], est(tasks[0]), half, est, Limit{Max: 4})); len(got) != 1 {
		t.Errorf("one running: got %v", got)
	}
	// A limit reached: nothing starts.
	full := fresh
	full.Rejected = true
	if got := Select(tasks, nil, Cost{}, full, est, Limit{Max: 4}); len(got.Start) != 0 || len(got.Waiting) != 4 {
		t.Errorf("rejected: %+v", got)
	}
	// A task bigger than the room still starts alone in a fresh window...
	big := []Task{{ID: "T-9", Size: "L"}, {ID: "T-10", Size: "S"}}
	low := fresh
	low.FiveHour = 0.3
	if got := ids(Select(big, nil, Cost{}, low, est, Limit{Max: 4})); len(got) != 1 || got[0] != "T-9" {
		t.Errorf("big alone: got %v", got)
	}
	// ...but not when the window is mostly used.
	if got := ids(Select(big[:1], nil, Cost{}, half, est, Limit{Max: 4})); len(got) != 0 {
		t.Errorf("big in a used window: got %v", got)
	}
	// The weekly window counts too.
	week := fresh
	week.SevenDay = 0.94
	if got := ids(Select(tasks, nil, Cost{}, week, est, Limit{Max: 4})); len(got) != 0 {
		t.Errorf("weekly nearly full: got %v", got)
	}
	// Unknown usage (API billing): only the parallel limit applies.
	if got := ids(Select(tasks, nil, Cost{}, Usage{}, est, Limit{Max: 2})); len(got) != 2 {
		t.Errorf("unknown usage: got %v", got)
	}
	// Conflicting tasks never run together.
	clash := []Task{{ID: "T-1", Size: "S", Area: "auth"}, {ID: "T-2", Size: "S", Area: "auth"}, {ID: "T-3", Size: "S", Exclusive: true}, {ID: "T-4", Size: "S"}}
	if got := ids(Select(clash, nil, Cost{}, fresh, est, Limit{Max: 4})); len(got) != 2 || got[0] != "T-1" || got[1] != "T-4" {
		t.Errorf("conflicts: got %v", got)
	}
}

// A size with no measured task is scaled from the nearest measured size, so
// a small task is never estimated above a bigger one.
func TestEstimateTokensScalesFromMeasuredSizes(t *testing.T) {
	h := &History{Tokens: map[string][]int64{"claude/standard/M": {90_000, 60_000}}}
	m, measured := h.EstimateTokens("claude", ModelStandard, "M")
	s, sMeasured := h.EstimateTokens("claude", ModelStandard, "S")
	l, _ := h.EstimateTokens("claude", ModelStandard, "L")
	if m != 75_000 || !measured || sMeasured || s != 25_000 || l != 187_500 {
		t.Fatalf("S %d (measured %v), M %d (measured %v), L %d", s, sMeasured, m, measured, l)
	}
	if other, measured := h.EstimateTokens("claude", ModelDeep, "S"); other != tokenGuess["S"] || measured {
		t.Fatalf("another model has no measurements: %d %v", other, measured)
	}
}
