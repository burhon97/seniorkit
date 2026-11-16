package run

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func TestParseEvent(t *testing.T) {
	now := time.Now()
	// A real rate_limit_event from Claude Code (2.1.x).
	rl := `{"type":"rate_limit_event","rate_limit_info":{"status":"allowed","resetsAt":1794678600,"rateLimitType":"five_hour","overageStatus":"rejected","isUsingOverage":false,"unifiedWindows":{"five_hour":{"utilization":0.82,"resetsAt":1794678600,"status":"allowed"},"seven_day":{"utilization":0.39,"resetsAt":1795093200,"status":"allowed"}}},"session_id":"s1"}`
	ev, ok := parseEvent([]byte(rl), now)
	if !ok || ev.Usage == nil {
		t.Fatal("rate_limit_event not parsed")
	}
	u := *ev.Usage
	if !u.Known || u.FiveHour != 0.82 || u.SevenDay != 0.39 || u.Rejected || u.FiveHourResets.Unix() != 1794678600 || u.SevenDayResets.Unix() != 1795093200 {
		t.Errorf("usage %+v", u)
	}

	rejected := `{"type":"rate_limit_event","rate_limit_info":{"status":"rejected","unifiedWindows":{"five_hour":{"utilization":1,"resetsAt":1794678600,"status":"rejected"}}}}`
	if ev, _ := parseEvent([]byte(rejected), now); ev.Usage == nil || !ev.Usage.Rejected {
		t.Error("rejected not seen")
	}

	init := `{"type":"system","subtype":"init","session_id":"abc"}`
	if ev, ok := parseEvent([]byte(init), now); !ok || ev.SessionID != "abc" {
		t.Error("session id not read")
	}

	done := `{"type":"result","subtype":"success","is_error":false,"result":"T-1 done.","total_cost_usd":1.5,"session_id":"abc"}`
	if ev, _ := parseEvent([]byte(done), now); !ev.Done || ev.IsError || ev.LimitHit || ev.Text != "T-1 done." || ev.CostUSD != 1.5 {
		t.Errorf("result %+v", ev)
	}
	limit := `{"type":"result","is_error":true,"result":"Claude AI usage limit reached|1794678600","session_id":"abc"}`
	if ev, _ := parseEvent([]byte(limit), now); !ev.LimitHit {
		t.Error("usage limit not detected")
	}
	status429 := `{"type":"result","is_error":true,"api_error_status":429,"result":"Too many requests"}`
	if ev, _ := parseEvent([]byte(status429), now); !ev.LimitHit {
		t.Error("429 not detected")
	}
	other := `{"type":"result","is_error":true,"result":"Tool failed"}`
	if ev, _ := parseEvent([]byte(other), now); ev.LimitHit {
		t.Error("an ordinary error is not a limit")
	}
	for _, line := range []string{`{"type":"assistant","message":{}}`, `garbage`, `{"type":"rate_limit_event"}`} {
		if _, ok := parseEvent([]byte(line), now); ok {
			t.Errorf("%s must be ignored", line)
		}
	}
}

func TestNeedsDecision(t *testing.T) {
	if q := needsDecision("Built half.\nNEEDS-DECISION: Use Stripe or pay at the salon? I recommend pay at the salon."); q != "Use Stripe or pay at the salon? I recommend pay at the salon." {
		t.Errorf("got %q", q)
	}
	if needsDecision("All done.") != "" {
		t.Error("no question expected")
	}
}

func TestBuildPrompt(t *testing.T) {
	p := buildPrompt(Claude{}, Task{ID: "T-3", Title: "Free times"}, "Use Better Auth", 3102, promptModel{})
	for _, s := range []string{"/seniorkit:build T-3\n", "do not ask to start", "Decisions the user made up front: Use Better Auth", "PORT=3102 is already set", "http://localhost:3102", "one simple command per Bash call", ".seniorkit-tmp/", "including qa-engineer", "Never push", "NEEDS-DECISION:"} {
		if !strings.Contains(p, s) {
			t.Errorf("prompt lacks %q:\n%s", s, p)
		}
	}
}

func TestWithPort(t *testing.T) {
	got := withPort([]string{"Read", "Bash(npm:*)", "Bash(git add:*)", "Bash(go:*)"}, 3101)
	for _, want := range []string{"Bash(npm:*)", "Bash(PORT=3101 npm:*)", "Bash(PORT=3101 go:*)"} {
		if !slices.Contains(got, want) {
			t.Errorf("missing %s in %v", want, got)
		}
	}
	if slices.Contains(got, "Bash(PORT=3101 git add:*)") {
		t.Error("only runtimes get the PORT form")
	}
}
