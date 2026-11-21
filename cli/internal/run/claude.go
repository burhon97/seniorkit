package run

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Claude starts headless Claude Code sessions.
type Claude struct {
	Bin string // the claude binary; "claude" when empty
}

func (c Claude) bin() string {
	if c.Bin == "" {
		return "claude"
	}
	return c.Bin
}

// Event is what SeniorKit reads from a session's stream-json output.
type Event struct {
	SessionID string
	Usage     *Usage // a rate_limit_event
	Done      bool   // the result event
	IsError   bool
	LimitHit  bool // the session stopped because a usage limit was reached
	Text      string
	CostUSD   float64
	Tokens    int64  // an assistant message's input, output, and cache-write tokens
	MsgID     string // the message id, to count each message once
	Detail    TokenUse
	// Violation names a model above the task's approved one that one of its
	// agents ran; the run stops the task.
	Violation                       string
	ViolationModel, ViolationEffort string
}

// TokenUse splits a task's tokens as the agent reports them.
type TokenUse struct {
	Input       int64 `json:"input,omitempty"`
	CachedInput int64 `json:"cachedInput,omitempty"`
	CacheWrite  int64 `json:"cacheWrite,omitempty"`
	Output      int64 `json:"output,omitempty"`
	Reasoning   int64 `json:"reasoning,omitempty"` // part of output, where the agent reports it
}

func (t *TokenUse) add(o TokenUse) {
	t.Input += o.Input
	t.CachedInput += o.CachedInput
	t.CacheWrite += o.CacheWrite
	t.Output += o.Output
	t.Reasoning += o.Reasoning
}

// minus returns t - o, never below zero in any field.
func (t TokenUse) minus(o TokenUse) TokenUse {
	return TokenUse{
		Input:       max(0, t.Input-o.Input),
		CachedInput: max(0, t.CachedInput-o.CachedInput),
		CacheWrite:  max(0, t.CacheWrite-o.CacheWrite),
		Output:      max(0, t.Output-o.Output),
		Reasoning:   max(0, t.Reasoning-o.Reasoning),
	}
}

var limitTextRe = regexp.MustCompile(`(?i)(usage|rate|session|weekly)\s+limit|limit (reached|resets)|out of (usage|credits)`)

// parseEvent decodes one stream-json line; ok is false for lines SeniorKit
// does not use.
func parseEvent(line []byte, now time.Time) (Event, bool) {
	var raw struct {
		Type      string  `json:"type"`
		SessionID string  `json:"session_id"`
		IsError   bool    `json:"is_error"`
		Result    string  `json:"result"`
		APIStatus any     `json:"api_error_status"`
		CostUSD   float64 `json:"total_cost_usd"`
		Message   *struct {
			ID    string `json:"id"`
			Usage *struct {
				Input       int64 `json:"input_tokens"`
				Output      int64 `json:"output_tokens"`
				CacheCreate int64 `json:"cache_creation_input_tokens"`
			} `json:"usage"`
		} `json:"message"`
		Info *struct {
			Status   string `json:"status"`
			ResetsAt int64  `json:"resetsAt"`
			Type     string `json:"rateLimitType"`
			Windows  map[string]struct {
				Utilization float64 `json:"utilization"`
				ResetsAt    int64   `json:"resetsAt"`
				Status      string  `json:"status"`
			} `json:"unifiedWindows"`
		} `json:"rate_limit_info"`
	}
	if json.Unmarshal(line, &raw) != nil {
		return Event{}, false
	}
	ev := Event{SessionID: raw.SessionID}
	switch raw.Type {
	case "system":
		return ev, ev.SessionID != ""
	case "assistant":
		if raw.Message == nil || raw.Message.Usage == nil {
			return Event{}, false
		}
		u := raw.Message.Usage
		ev.Tokens, ev.MsgID = u.Input+u.Output+u.CacheCreate, raw.Message.ID
		ev.Detail = TokenUse{Input: u.Input, CacheWrite: u.CacheCreate, Output: u.Output}
		return ev, ev.Tokens > 0
	case "rate_limit_event":
		if raw.Info == nil {
			return Event{}, false
		}
		u := Usage{Known: true, At: now, Rejected: raw.Info.Status == "rejected", Source: "claude"}
		if w, ok := raw.Info.Windows["five_hour"]; ok {
			u.FiveHour, u.FiveHourResets = w.Utilization, fromUnix(w.ResetsAt)
			u.Rejected = u.Rejected || w.Status == "rejected"
		}
		if w, ok := raw.Info.Windows["seven_day"]; ok {
			u.SevenDay, u.SevenDayResets = w.Utilization, fromUnix(w.ResetsAt)
			u.Rejected = u.Rejected || w.Status == "rejected"
		}
		if len(raw.Info.Windows) == 0 && raw.Info.Type == "five_hour" {
			u.FiveHourResets = fromUnix(raw.Info.ResetsAt)
		}
		ev.Usage = &u
		return ev, true
	case "result":
		ev.Done, ev.IsError, ev.Text, ev.CostUSD = true, raw.IsError, raw.Result, raw.CostUSD
		status := fmt.Sprint(raw.APIStatus)
		ev.LimitHit = raw.IsError && (status == "429" || limitTextRe.MatchString(raw.Result))
		return ev, true
	}
	return Event{}, false
}

func fromUnix(s int64) time.Time {
	if s <= 0 {
		return time.Time{}
	}
	return time.Unix(s, 0).UTC()
}

// Probe asks Claude Code for the current usage with the smallest possible
// session (one turn on the fastest model).
func (c Claude) Probe(ctx context.Context) (Usage, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, c.bin(), "-p", "Reply with OK.", //nolint:gosec // G204: the claude binary with fixed arguments
		"--output-format", "stream-json", "--verbose",
		"--model", "haiku", "--max-turns", "1")
	cmd.Stdin = nil
	out, err := cmd.StdoutPipe()
	if err != nil {
		return Usage{}, err
	}
	if err := cmd.Start(); err != nil {
		return Usage{}, fmt.Errorf("start %s: %w", c.bin(), err)
	}
	var u Usage
	noBuild := false
	sc := bufio.NewScanner(out)
	sc.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	for sc.Scan() {
		if cmds, ok := initCommands(sc.Bytes()); ok {
			noBuild = !slices.Contains(cmds, buildSlashCommand)
		}
		if ev, ok := parseEvent(sc.Bytes(), time.Now()); ok && ev.Usage != nil {
			u = *ev.Usage
		}
	}
	_ = cmd.Wait()
	if noBuild {
		return u, errNoPlugin
	}
	if !u.Known {
		return u, errNoUsage
	}
	return u, nil
}

// buildSlashCommand is the plugin command every task session runs.
const buildSlashCommand = "seniorkit:build"

// errNoPlugin reports that Claude Code does not have SeniorKit's plugin: a
// session would then read "/seniorkit:build T-1" as plain text and build
// without the agent team, or be blocked on permissions.
var errNoPlugin = errors.New("Claude Code does not have SeniorKit's commands (/seniorkit:build), so the tasks cannot run: " + //nolint:staticcheck // ST1005: starts with a product name
	"in Claude Code, type `/plugin marketplace add burhon97/senior-kit` and then `/plugin install seniorkit@seniorkit`")

// initCommands reads the slash commands a session lists when it starts
// (the stream's system init event). ok is false for any other line, and for
// Claude Code versions that do not list them.
func initCommands(line []byte) (cmds []string, ok bool) {
	if !bytes.Contains(line, []byte(`"slash_commands"`)) {
		return nil, false
	}
	var raw struct {
		Type     string   `json:"type"`
		Subtype  string   `json:"subtype"`
		Commands []string `json:"slash_commands"`
	}
	if json.Unmarshal(line, &raw) != nil || raw.Type != "system" || raw.Subtype != "init" || len(raw.Commands) == 0 {
		return nil, false
	}
	return raw.Commands, true
}

// Session is one running headless Claude Code session.
type Session struct {
	Events <-chan Event
	cmd    *exec.Cmd
	done   chan error
}

// SessionSpec is how to start a session.
type SessionSpec struct {
	Dir     string
	Prompt  string
	Resume  string   // a session id to continue
	Allowed []string // --allowedTools
	Env     []string // extra KEY=VALUE pairs
	Log     io.Writer
	// Model is the task's tier, mapped to the agent's model by Routing;
	// empty keeps the user's default model.
	Model   ModelTier
	Routing Routing
	// Ceiling is the strongest tier the user approved for the task; an
	// agent found above it stops the task.
	Ceiling ModelTier
}

// Start launches a session. Its events arrive on Events, which closes when
// the process exits; Wait then returns its exit error.
func (c Claude) Start(ctx context.Context, s SessionSpec) (*Session, error) {
	args := []string{"-p", s.Prompt, "--output-format", "stream-json", "--verbose", "--permission-mode", "acceptEdits"}
	if s.Resume != "" {
		args = append(args, "--resume", s.Resume)
	}
	margs, menv := claudeModelArgs(s)
	args = append(args, margs...)
	if len(s.Allowed) > 0 {
		args = append(args, "--allowedTools")
		args = append(args, s.Allowed...)
	}
	cmd := exec.CommandContext(ctx, c.bin(), args...) //nolint:gosec // G204: the claude binary with SeniorKit's own arguments
	cmd.Dir = s.Dir
	cmd.Env = append(append(os.Environ(), s.Env...), menv...)
	cmd.Stdin = nil
	setProcessGroup(cmd)
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if s.Log != nil {
		cmd.Stderr = s.Log
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start %s: %w", c.bin(), err)
	}
	trackGroup(cmd)
	events := make(chan Event, 64)
	sess := &Session{Events: events, cmd: cmd, done: make(chan error, 1)}
	go func() {
		defer close(events)
		sc := bufio.NewScanner(out)
		sc.Buffer(make([]byte, 0, 64*1024), 64*1024*1024)
		for sc.Scan() {
			line := sc.Bytes()
			if s.Log != nil {
				_, _ = s.Log.Write(append(append([]byte(nil), line...), '\n'))
			}
			if ev, ok := parseEvent(line, time.Now()); ok {
				events <- ev
			}
		}
		err := cmd.Wait()
		untrackGroup(cmd)
		sess.done <- err
	}()
	return sess, nil
}

// claudeModelArgs sets the session's model and pins every subagent to it:
// with CLAUDE_CODE_SUBAGENT_MODEL_FORCE the Agent tool cannot pick another
// model, so nothing stronger than the approved one runs. If the model is
// unavailable, Claude Code falls back to the next cheaper one, never up.
func claudeModelArgs(s SessionSpec) (args, env []string) {
	if s.Model == "" {
		return nil, nil
	}
	model := s.Routing.claudeModel(s.Model)
	args = []string{"--model", model}
	if low := s.Model.lower(); low != "" {
		if fb := s.Routing.claudeModel(low); fb != model {
			args = append(args, "--fallback-model", fb)
		}
	}
	return args, []string{"CLAUDE_CODE_SUBAGENT_MODEL=" + model, "CLAUDE_CODE_SUBAGENT_MODEL_FORCE=1"}
}

// Wait returns the exit error once Events is closed.
func (s *Session) Wait() error { return <-s.done }

// needsDecision returns the question a session stopped on, if any.
func needsDecision(text string) string {
	for line := range strings.SplitSeq(text, "\n") {
		if _, q, ok := strings.Cut(line, "NEEDS-DECISION:"); ok {
			return strings.TrimSpace(q)
		}
	}
	return ""
}
