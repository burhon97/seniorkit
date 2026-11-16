package run

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestParseCodexEvent(t *testing.T) {
	cases := []struct {
		line string
		want Event
		ok   bool
	}{
		{`{"type":"thread.started","thread_id":"0199a"}`, Event{SessionID: "0199a"}, true},
		{`{"type":"item.completed","item":{"id":"i","type":"agent_message","text":"Done."}}`, Event{Text: "Done."}, true},
		{`{"type":"item.completed","item":{"id":"i","type":"reasoning","text":"hmm"}}`, Event{}, false},
		{`{"type":"turn.completed","usage":{"input_tokens":1000,"cached_input_tokens":400,"output_tokens":50,"reasoning_output_tokens":30}}`,
			Event{Done: true, Tokens: 650, Detail: TokenUse{Input: 1000, CachedInput: 400, Output: 50, Reasoning: 30}}, true},
		{`{"type":"turn.failed","error":{"message":"You've hit your usage limit. Upgrade to Pro or try again at 3:05 PM."}}`, Event{Done: true, IsError: true, LimitHit: true, Text: "You've hit your usage limit. Upgrade to Pro or try again at 3:05 PM."}, true},
		{`{"type":"error","message":"stream disconnected"}`, Event{Done: true, IsError: true, Text: "stream disconnected"}, true},
		{`{"type":"turn.started"}`, Event{}, false},
		{`not json`, Event{}, false},
	}
	for _, c := range cases {
		got, ok := parseCodexEvent([]byte(c.line))
		if ok != c.ok || got != c.want {
			t.Errorf("%s:\n got %+v %v\nwant %+v %v", c.line, got, ok, c.want, c.ok)
		}
	}
}

func TestLastRateLimits(t *testing.T) {
	log := `{"timestamp":"2026-11-15T09:00:00.000Z","type":"session_meta","payload":{"id":"x"}}
{"timestamp":"2026-11-15T09:01:00.000Z","type":"event_msg","payload":{"type":"token_count","info":null,"rate_limits":{"primary":{"used_percent":20,"window_minutes":300,"resets_at":1763200000},"secondary":{"used_percent":5,"window_minutes":10080,"resets_at":1763700000}}}}
{"timestamp":"2026-11-15T09:30:00.000Z","type":"event_msg","payload":{"type":"token_count","info":{},"rate_limits":{"primary":{"used_percent":61,"window_minutes":10080,"resets_at":1763700000},"secondary":{"used_percent":34,"window_minutes":300,"resets_at":1763200000},"rate_limit_reached_type":null}}}
`
	u, ok := lastRateLimits([]byte(log))
	if !ok || !u.Known || u.Rejected {
		t.Fatalf("%+v %v", u, ok)
	}
	// The latest line wins, and the windows are told apart by length, not
	// by primary and secondary.
	if u.FiveHour != 0.34 || u.SevenDay != 0.61 || u.FiveHourResets.Unix() != 1763200000 || u.At.Minute() != 30 {
		t.Errorf("%+v", u)
	}
	full := `{"type":"event_msg","payload":{"rate_limits":{"primary":{"used_percent":100,"window_minutes":300},"rate_limit_reached_type":"rate_limit_reached"}}}`
	if u, ok := lastRateLimits([]byte(full)); !ok || !u.Rejected {
		t.Errorf("limit reached: %+v", u)
	}
	if _, ok := lastRateLimits([]byte(`{"type":"event_msg","payload":{"rate_limits":null}}`)); ok {
		t.Error("no windows must be unknown")
	}
}

func TestCodexDetectTier(t *testing.T) {
	t.Setenv("CODEX_API_KEY", "")
	t.Setenv("OPENAI_API_KEY", "")
	jwt := func(claims string) string {
		return "e30." + base64.RawURLEncoding.EncodeToString([]byte(claims)) + ".sig"
	}
	cases := map[string]Tier{
		`{"https://api.openai.com/auth":{"chatgpt_plan_type":"plus"}}`:       TierCodexPlus,
		`{"https://api.openai.com/auth":{"chatgpt_plan_type":"pro"}}`:        TierCodexPro,
		`{"https://api.openai.com/auth":{"chatgpt_plan_type":"prolite"}}`:    TierCodexPro,
		`{"https://api.openai.com/auth":{"chatgpt_plan_type":"business"}}`:   TierCodexBusiness,
		`{"https://api.openai.com/auth":{"chatgpt_plan_type":"team"}}`:       TierCodexBusiness,
		`{"https://api.openai.com/auth":{"chatgpt_plan_type":"enterprise"}}`: TierCodexEnterprise,
		`{"https://api.openai.com/auth":{"chatgpt_plan_type":"edu_plus"}}`:   TierCodexEnterprise,
		`{"https://api.openai.com/auth":{"chatgpt_plan_type":"new_plan"}}`:   TierUnknown,
		`{}`: TierUnknown,
	}
	for claims, want := range cases {
		home := t.TempDir()
		auth := `{"auth_mode":"chatgpt","tokens":{"id_token":"` + jwt(claims) + `","access_token":"x"}}`
		if err := os.WriteFile(filepath.Join(home, "auth.json"), []byte(auth), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := (Codex{Home: home}).DetectTier(""); got != want {
			t.Errorf("%s: got %s, want %s", claims, got, want)
		}
	}
	if (Codex{Home: t.TempDir()}).DetectTier("") != TierUnknown {
		t.Error("no login must be unknown")
	}
	t.Setenv("CODEX_API_KEY", "x")
	if (Codex{Home: t.TempDir()}).DetectTier("") != TierAPI {
		t.Error("an API key means API billing")
	}
}

func TestCodexArgs(t *testing.T) {
	c := Codex{Writable: []string{"/repo/.git", "/home/me/.npm"}}
	start := c.args(SessionSpec{Prompt: "$seniorkit-build T-1"})
	resume := c.args(SessionSpec{Prompt: "Continue.", Resume: "0199a"})
	for _, a := range [][]string{start, resume} {
		joined := strings.Join(a, " ")
		for _, want := range []string{"exec --json", "--sandbox workspace-write", `approval_policy="never"`, "network_access=true", "--add-dir /repo/.git --add-dir /home/me/.npm"} {
			if !strings.Contains(joined, want) {
				t.Errorf("%v lacks %q", a, want)
			}
		}
	}
	// The options come before resume, so they apply to the resumed session.
	if i := slices.Index(resume, "resume"); i < 0 || resume[i+1] != "0199a" || resume[len(resume)-1] != "Continue." || slices.Index(resume, "--sandbox") > i {
		t.Errorf("resume args %v", resume)
	}
	if p := buildPrompt(Codex{}, Task{ID: "T-2"}, "", 3101, promptModel{}); !strings.HasPrefix(p, "$seniorkit-build T-2") || strings.Contains(p, "Bash tool's background option") {
		t.Errorf("codex prompt:\n%s", p)
	}
}
