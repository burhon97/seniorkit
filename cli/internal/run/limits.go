package run

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Usage is the share of the Claude subscription's limits already used, as
// Claude Code reports it in the rate_limit_event of a headless session.
// Utilization is relative to the user's own plan, so it needs no token math.
type Usage struct {
	Known          bool      `json:"known"`
	FiveHour       float64   `json:"fiveHour"` // 0..1
	SevenDay       float64   `json:"sevenDay"` // 0..1
	FiveHourResets time.Time `json:"fiveHourResets,omitzero"`
	SevenDayResets time.Time `json:"sevenDayResets,omitzero"`
	Rejected       bool      `json:"rejected,omitempty"` // a limit is reached right now
	At             time.Time `json:"at,omitzero"`
	// Source is where the numbers came from: "claude" (its rate limit
	// events), "codex" (its app server), or "codex session log".
	Source string `json:"source,omitempty"`
}

// Tier is the user's Claude plan, used only to guess task costs before
// SeniorKit has measured any.
type Tier string

// Plans SeniorKit knows. Unknown means it could not tell and should ask.
const (
	TierPro         Tier = "pro"
	TierMax5        Tier = "max5"
	TierMax20       Tier = "max20"
	TierTeam        Tier = "team"
	TierTeamPremium Tier = "team-premium"
	TierEnterprise  Tier = "enterprise"
	TierAPI         Tier = "api"
	TierUnknown     Tier = "unknown"
)

// Tiers lists the accepted --plan values.
var Tiers = []Tier{TierPro, TierMax5, TierMax20, TierTeam, TierTeamPremium, TierEnterprise, TierAPI,
	TierCodexPlus, TierCodexPro, TierCodexBusiness, TierCodexEnterprise}

// windowScale is how many Pro-sized five-hour windows each plan holds,
// a rough prior that measured costs replace after the first task.
var windowScale = map[Tier]float64{
	TierPro: 1, TierTeam: 1.25, TierEnterprise: 1.25, TierMax5: 5, TierTeamPremium: 6.25, TierMax20: 20, TierUnknown: 1,
	// Codex: Plus about a Claude Pro window, Pro about six Plus windows.
	TierCodexPlus: 1, TierCodexBusiness: 1, TierCodexEnterprise: 1, TierCodexPro: 6,
}

// proCost is the guessed share of a Pro five-hour window one task uses,
// by size, with the whole agent team (dev, tests, reviews, QA).
var proCost = map[string]float64{"S": 0.25, "M": 0.5, "L": 1.0, "": 0.5}

// DetectTier reads the plan Claude Code caches in ~/.claude.json. Its field
// values are internal and may change, so anything unrecognized is Unknown.
func DetectTier(home string) Tier {
	if os.Getenv("ANTHROPIC_API_KEY") != "" {
		return TierAPI
	}
	data, err := os.ReadFile(filepath.Join(home, ".claude.json")) //nolint:gosec // G304: the user's own Claude Code config
	if err != nil {
		return TierUnknown
	}
	var cfg struct {
		OAuth map[string]any `json:"oauthAccount"`
	}
	if json.Unmarshal(data, &cfg) != nil || cfg.OAuth == nil {
		return TierUnknown
	}
	field := func(k string) string { s, _ := cfg.OAuth[k].(string); return strings.ToLower(s) }
	tiers := field("userRateLimitTier") + " " + field("organizationRateLimitTier")
	org, seat := field("organizationType"), field("seatTier")
	switch {
	case strings.Contains(tiers, "max_20x") || strings.Contains(tiers, "max20"):
		return TierMax20
	case strings.Contains(tiers, "max_5x") || strings.Contains(tiers, "max5"):
		return TierMax5
	case strings.Contains(org, "enterprise"):
		return TierEnterprise
	case strings.Contains(org, "team") && strings.Contains(seat, "premium"):
		return TierTeamPremium
	case strings.Contains(org, "team"):
		return TierTeam
	case strings.Contains(org, "pro") || strings.Contains(tiers, "pro"):
		return TierPro
	}
	return TierUnknown
}

// Cost is a task's expected share of each usage window.
type Cost struct {
	FiveHour float64 `json:"fiveHour"`
	SevenDay float64 `json:"sevenDay"`
	Measured bool    `json:"measured"` // from past runs, not the plan guess
}

// History keeps the measured cost of past tasks per plan and size, so the
// estimates follow this user's real projects and limits.
type History struct {
	Tier Tier `json:"tier,omitempty"` // the Claude plan the user named, when detection failed
	// CodexTier is the Codex plan the user named.
	CodexTier Tier              `json:"codexTier,omitempty"`
	Costs     map[string][]Cost `json:"costs,omitempty"` // key: tier/size, or tier/size/model
	// Tokens are the tokens past tasks took, key: agent/model/size.
	Tokens map[string][]int64 `json:"tokens,omitempty"`
	// Overhead is what one agent took on this computer, learned from runs.
	Overhead Overhead `json:"overhead,omitzero"`
}

const historySize = 5

func historyKey(t Tier, size string) string { return string(t) + "/" + size }

// LoadHistory reads the history file; a missing or broken file is empty.
func LoadHistory(path string) *History {
	h := &History{Costs: map[string][]Cost{}, Tokens: map[string][]int64{}}
	data, err := os.ReadFile(path) //nolint:gosec // G304: SeniorKit's own file in the user's config dir
	if err == nil {
		_ = json.Unmarshal(data, h)
	}
	if h.Costs == nil {
		h.Costs = map[string][]Cost{}
	}
	if h.Tokens == nil {
		h.Tokens = map[string][]int64{}
	}
	return h
}

// Save writes the history file.
func (h *History) Save(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(h, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o600)
}

// Record adds a measured cost, keeping the latest few per plan and size.
func (h *History) Record(t Tier, size string, c Cost) {
	if c.FiveHour <= 0 && c.SevenDay <= 0 {
		return
	}
	c.Measured = true
	k := historyKey(t, size)
	h.Costs[k] = append(h.Costs[k], c)
	if n := len(h.Costs[k]); n > historySize {
		h.Costs[k] = h.Costs[k][n-historySize:]
	}
}

// Estimate is the expected cost of a task: the mean of the measured costs
// plus 20%, or the plan guess when nothing was measured yet.
func (h *History) Estimate(t Tier, size string) Cost {
	if size == "" {
		size = "M"
	}
	if past := h.Costs[historyKey(t, size)]; len(past) > 0 {
		return meanCost(past)
	}
	scale := windowScale[t]
	if scale == 0 {
		scale = 1
	}
	five := proCost[size] / scale
	// A week holds several five-hour windows; guess eight until measured.
	return Cost{FiveHour: five, SevenDay: five / 8}
}

// EstimateModel is the expected cost of a task on one model tier: what such
// tasks took on that tier, else the tier-less measurements (taken on the
// standard tier) or the plan guess, scaled by how fast the tier uses the
// windows.
func (h *History) EstimateModel(agent string, t Tier, size string, m ModelTier) Cost {
	if m == "" {
		return h.Estimate(t, size)
	}
	if size == "" {
		size = "M"
	}
	if past := h.Costs[historyKey(t, size)+"/"+string(m)]; len(past) > 0 {
		return meanCost(past)
	}
	c := h.Estimate(t, size)
	w := weight(agent, m)
	return Cost{FiveHour: c.FiveHour * w, SevenDay: c.SevenDay * w, Measured: c.Measured}
}

// RecordModel adds a measured cost for one model tier.
func (h *History) RecordModel(t Tier, size string, m ModelTier, c Cost) {
	if m == "" {
		h.Record(t, size, c)
		return
	}
	if size == "" {
		size = "M"
	}
	h.Record(t, size+"/"+string(m), c)
}

func meanCost(past []Cost) Cost {
	var c Cost
	for _, p := range past {
		c.FiveHour += p.FiveHour
		c.SevenDay += p.SevenDay
	}
	n := float64(len(past))
	return Cost{FiveHour: 1.2 * c.FiveHour / n, SevenDay: 1.2 * c.SevenDay / n, Measured: true}
}

// EstimateTokens is the tokens a task is expected to take: the mean of the
// last measured tasks of its agent, tier, and size, else a first guess.
func (h *History) EstimateTokens(agent string, m ModelTier, size string) (int64, bool) {
	if size == "" {
		size = "M"
	}
	if past := h.Tokens[agent+"/"+string(m)+"/"+size]; len(past) > 0 {
		var sum int64
		for _, p := range past {
			sum += p
		}
		return sum / int64(len(past)), true
	}
	// No task of this size was measured yet. Scale from the nearest size
	// that was, so a small task is never estimated above a bigger one.
	for _, other := range nearestSizes[size] {
		past := h.Tokens[agent+"/"+string(m)+"/"+other]
		if len(past) == 0 || tokenGuess[other] == 0 {
			continue
		}
		var sum int64
		for _, p := range past {
			sum += p
		}
		mean := float64(sum) / float64(len(past))
		return int64(mean * float64(tokenGuess[size]) / float64(tokenGuess[other])), false
	}
	return tokenGuess[size], false
}

// nearestSizes lists, for a size, the other sizes from nearest to farthest.
var nearestSizes = map[string][]string{"S": {"M", "L"}, "M": {"S", "L"}, "L": {"M", "S"}}

// RecordTokens adds what a finished task took.
func (h *History) RecordTokens(agent string, m ModelTier, size string, tokens int64) {
	if tokens <= 0 {
		return
	}
	if size == "" {
		size = "M"
	}
	k := agent + "/" + string(m) + "/" + size
	h.Tokens[k] = append(h.Tokens[k], tokens)
	if n := len(h.Tokens[k]); n > historySize {
		h.Tokens[k] = h.Tokens[k][n-historySize:]
	}
}

// Reserve is the share of each window kept free, so the user's own Claude
// sessions and the merges still have room.
const (
	ReserveFiveHour = 0.10
	ReserveSevenDay = 0.05
)

// Selection is which ready tasks to start now, and why the rest wait.
type Selection struct {
	Start   []Task            `json:"start"`
	Waiting map[string]string `json:"waiting,omitempty"` // task id -> reason
}

// Limit is how many tasks may run at once, and why, for the tasks that wait.
type Limit struct {
	Max int
	Why string
}

// Select picks the ready tasks to start: in plan order, never two that
// conflict, at most limit.Max running at once, and only as many as the usage
// left can finish. running are the tasks already in progress, with their costs.
func Select(ready []Task, running []Task, runningCost Cost, u Usage, est func(Task) Cost, limit Limit) Selection {
	sel := Selection{Start: []Task{}, Waiting: map[string]string{}}
	five, seven := runningCost.FiveHour, runningCost.SevenDay
	active := append([]Task(nil), running...)
	for _, t := range ready {
		if slices.ContainsFunc(active, func(r Task) bool { return r.ID == t.ID }) {
			continue
		}
		if len(active) >= limit.Max {
			why := limit.Why
			if why == "" {
				why = "the parallel limit is reached"
			}
			sel.Waiting[t.ID] = why
			continue
		}
		if slices.ContainsFunc(active, func(r Task) bool { return conflicts(r, t) }) {
			sel.Waiting[t.ID] = "it would conflict with a running task (same area, or it changes the database or dependencies)"
			continue
		}
		c := est(t)
		fits := !u.Known || (u.FiveHour+five+c.FiveHour <= 1-ReserveFiveHour && u.SevenDay+seven+c.SevenDay <= 1-ReserveSevenDay)
		// A task bigger than a whole window still starts alone in a fresh
		// window: it pauses at the limit and resumes after the reset.
		alone := len(active) == 0 && u.Known && !u.Rejected && u.FiveHour < 0.5 && u.SevenDay+c.SevenDay <= 1-ReserveSevenDay
		if u.Rejected || (!fits && !alone) {
			sel.Waiting[t.ID] = "not enough usage left in this window; it starts after the reset"
			continue
		}
		sel.Start = append(sel.Start, t)
		active = append(active, t)
		five += c.FiveHour
		seven += c.SevenDay
	}
	return sel
}

// errNoUsage means Claude Code reported no usage; the API and some plans do
// not, and then only the parallel limit applies.
var errNoUsage = errors.New("claude reported no usage limits")
