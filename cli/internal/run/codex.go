package run

import (
	"bufio"
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Codex starts headless Codex sessions (`codex exec --json`).
//
// Codex does not report the usage left in exec's output; it writes it to the
// session's log (rollout) file under $CODEX_HOME/sessions, as the
// rate_limits of its token_count events. SeniorKit reads it from there.
type Codex struct {
	Bin string // the codex binary; "codex" when empty
	// Home is the Codex home ($CODEX_HOME, else ~/.codex); empty finds it.
	Home string
	// Writable are extra folders the sandbox lets every session write: the
	// git folders a commit from a worktree writes (objects, the task
	// branches' refs and reflogs) and the package and build tools' caches.
	Writable []string
	// GitCommon is the repository's shared git folder. When set, each
	// session may also write its own worktree's metadata folder there, once
	// that folder is verified (worktreeGitDir).
	GitCommon string
	// Info is what the app server reported (models, usage, plan); nil
	// before discovery or on Codex versions without it.
	Info *CodexInfo
	// Poll is how often a running session's log is read for the usage left
	// and the tokens used; 30 seconds when zero.
	Poll time.Duration
}

// Name is the agent's id.
func (Codex) Name() string { return "codex" }

// Binary is the codex binary.
func (c Codex) Binary() string {
	if c.Bin == "" {
		return "codex"
	}
	return c.Bin
}

// BuildCommand runs SeniorKit's build skill, which `seniorkit setup`
// installs in ~/.agents/skills.
func (Codex) BuildCommand(id string) string {
	return "$seniorkit-build " + id + "\n\n(Follow the seniorkit-build skill, ~/.agents/skills/seniorkit-build/SKILL.md, for this task.)"
}

func (c Codex) home() string {
	if c.Home != "" {
		return c.Home
	}
	if h := os.Getenv("CODEX_HOME"); h != "" {
		return h
	}
	h, _ := os.UserHomeDir()
	return filepath.Join(h, ".codex")
}

// args builds `codex exec` arguments. The options come before `resume`, so
// they apply to a resumed session too. The sandbox lets the session write
// the worktree and the extra folders, and use the network (package installs,
// the docs); approvals are off because nobody is there to answer.
func (c Codex) args(s SessionSpec) []string {
	args := []string{"exec", "--json", "--skip-git-repo-check", "--sandbox", "workspace-write",
		"-c", "approval_policy=\"never\"", "-c", "sandbox_workspace_write.network_access=true"}
	for _, d := range c.Writable {
		args = append(args, "--add-dir", d)
	}
	if c.GitCommon != "" && s.Dir != "" {
		// The worktree's index, HEAD, and reflog live in its metadata folder.
		if gitdir, err := worktreeGitDir(c.GitCommon, s.Dir); err == nil {
			args = append(args, "--add-dir", gitdir)
		}
	}
	if s.Model != "" {
		// The session's model and effort, and the same as the default for
		// the agents it spawns; the run also watches what they use.
		ch := chooseCodex(s.Model, s.Routing, c.Info)
		if ch.Model != "" {
			args = append(args, "--model", ch.Model, "-c", fmt.Sprintf("agents.default_subagent_model=%q", ch.Model))
		}
		if ch.Effort != "" {
			args = append(args, "-c", fmt.Sprintf("model_reasoning_effort=%q", ch.Effort), "-c", fmt.Sprintf("agents.default_subagent_reasoning_effort=%q", ch.Effort))
		}
	}
	if s.Resume != "" {
		args = append(args, "resume", s.Resume)
	}
	return append(args, s.Prompt)
}

// Start launches a session; its events arrive on Events. While it runs, the
// usage is read from its log every 30 seconds.
func (c Codex) Start(ctx context.Context, s SessionSpec) (*Session, error) {
	cmd := exec.CommandContext(ctx, c.Binary(), c.args(s)...) //nolint:gosec // G204: the codex binary with SeniorKit's own arguments
	cmd.Dir = s.Dir
	cmd.Env = append(os.Environ(), s.Env...)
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
		return nil, fmt.Errorf("start %s: %w", c.Binary(), err)
	}
	trackGroup(cmd)
	events := make(chan Event, 64)
	sess := &Session{Events: events, cmd: cmd, done: make(chan error, 1)}
	lines := make(chan []byte, 64)
	go func() {
		defer close(lines)
		sc := bufio.NewScanner(out)
		sc.Buffer(make([]byte, 0, 64*1024), 64*1024*1024)
		for sc.Scan() {
			line := append([]byte(nil), sc.Bytes()...)
			if s.Log != nil {
				_, _ = s.Log.Write(append(append([]byte(nil), line...), '\n'))
			}
			lines <- line
		}
	}()
	go func() {
		defer close(events)
		tick := time.NewTicker(cmp.Or(c.Poll, 30*time.Second))
		defer tick.Stop()
		var thread, last string
		var final *Event
		started := time.Now()
		flagged := map[[2]string]bool{}
		// exec reports tokens only when the turn ends, which is too late to
		// stop a runaway session. The log has a running total, so the tokens
		// used since the last read are reported on every tick: base is the
		// total before this session (a resumed thread), sent what was
		// reported since.
		var base, sent TokenUse
		usage := func() {
			if data, ok := c.threadLog(thread); ok {
				if u, ok := lastRateLimits(data); ok {
					events <- Event{SessionID: thread, Usage: &u}
				}
				if total, ok := lastTokenTotal(data); ok {
					now := total.minus(base)
					if d := now.minus(sent); codexTokens(now) > codexTokens(sent) {
						events <- Event{SessionID: thread, Tokens: codexTokens(now) - codexTokens(sent), Detail: d}
						sent = now
					}
				}
			}
			// Any agent of this task on a model above what the user
			// approved is reported, and the run stops the task.
			if s.Model == "" {
				return
			}
			for _, m := range c.codexAgentModels(s.Dir, started) {
				if !flagged[m] && !codexAllowed(m[0], m[1], s.Ceiling, s.Routing, c.Info) {
					flagged[m] = true
					events <- Event{SessionID: thread, Violation: codexName(CodexChoice{Model: m[0], Effort: m[1]}), ViolationModel: m[0], ViolationEffort: m[1]}
				}
			}
		}
		tokenBase := func() {
			if data, ok := c.threadLog(thread); ok {
				base, _ = lastTokenTotal(data)
			}
		}
		for done := false; !done; {
			select {
			case line, ok := <-lines:
				if !ok {
					done = true
					break
				}
				ev, ok := parseCodexEvent(line)
				if !ok {
					continue
				}
				if ev.SessionID != "" && thread == "" {
					thread = ev.SessionID
					tokenBase()
				} else if ev.SessionID != "" {
					thread = ev.SessionID
				}
				switch {
				case ev.Text != "" && !ev.Done:
					last = ev.Text // the latest agent message
				case ev.Done:
					if ev.Text == "" {
						ev.Text = last
					}
					ev.SessionID = thread
					final = &ev // send it after the usage, which the runner reads first
					continue
				}
				if ev.SessionID != "" || ev.Tokens > 0 {
					ev.SessionID = thread
					events <- ev
				}
			case <-tick.C:
				usage()
			}
		}
		err := cmd.Wait()
		untrackGroup(cmd)
		usage()
		if final == nil {
			text := last
			if err != nil && text == "" {
				text = err.Error()
			}
			final = &Event{SessionID: thread, Done: true, IsError: err != nil, Text: text, LimitHit: err != nil && limitTextRe.MatchString(text)}
		}
		// What the ticks already reported is not counted again.
		final.Tokens = max(0, final.Tokens-codexTokens(sent))
		final.Detail = final.Detail.minus(sent)
		events <- *final
		sess.done <- err
	}()
	return sess, nil
}

// parseCodexEvent decodes one `codex exec --json` line: thread.started
// (the session id to resume), item.completed agent messages, turn.completed
// (token usage), and turn.failed or error (a failure, maybe a usage limit).
func parseCodexEvent(line []byte) (Event, bool) {
	var raw struct {
		Type     string `json:"type"`
		ThreadID string `json:"thread_id"`
		Usage    *struct {
			Input     int64 `json:"input_tokens"`
			Cached    int64 `json:"cached_input_tokens"`
			Output    int64 `json:"output_tokens"`
			Reasoning int64 `json:"reasoning_output_tokens"`
		} `json:"usage"`
		Item *struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"item"`
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
		Message string `json:"message"`
	}
	if json.Unmarshal(line, &raw) != nil {
		return Event{}, false
	}
	switch raw.Type {
	case "thread.started":
		return Event{SessionID: raw.ThreadID}, raw.ThreadID != ""
	case "item.completed":
		if raw.Item != nil && raw.Item.Type == "agent_message" && raw.Item.Text != "" {
			return Event{Text: raw.Item.Text}, true
		}
	case "turn.completed":
		ev := Event{Done: true}
		if raw.Usage != nil {
			ev.Detail = TokenUse{Input: raw.Usage.Input, CachedInput: raw.Usage.Cached, Output: raw.Usage.Output, Reasoning: raw.Usage.Reasoning}
			ev.Tokens = codexTokens(ev.Detail)
		}
		return ev, true
	case "turn.failed", "error":
		msg := raw.Message
		if raw.Error != nil && raw.Error.Message != "" {
			msg = raw.Error.Message
		}
		return Event{Done: true, IsError: true, Text: msg, LimitHit: limitTextRe.MatchString(msg)}, true
	}
	return Event{}, false
}

// Probe reads the usage from the Codex app server, which costs no tokens;
// on Codex versions without it, it runs the smallest session (one reply,
// read-only, in an empty folder) and reads the usage from its log.
func (c Codex) Probe(ctx context.Context) (Usage, error) {
	if info, err := c.Discover(ctx); err == nil && info.UsageOK {
		return info.Usage, nil
	}
	return c.probeSession(ctx)
}

func (c Codex) probeSession(ctx context.Context) (Usage, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	dir, err := os.MkdirTemp("", "seniorkit-probe")
	if err != nil {
		return Usage{}, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	cmd := exec.CommandContext(ctx, c.Binary(), "exec", "--json", "--skip-git-repo-check", "--sandbox", "read-only", "Reply with OK.") //nolint:gosec // G204: the codex binary with fixed arguments
	cmd.Dir = dir
	cmd.Stdin = nil
	out, err := cmd.Output()
	var thread string
	for line := range strings.SplitSeq(string(out), "\n") {
		if ev, ok := parseCodexEvent([]byte(line)); ok && ev.SessionID != "" {
			thread = ev.SessionID
		}
	}
	if u, ok := c.threadUsage(thread); ok {
		return u, nil
	}
	if err != nil {
		return Usage{}, fmt.Errorf("%s exec: %w", c.Binary(), err)
	}
	return Usage{}, errNoUsage
}

// codexTokens is what a Codex session added to the usage: uncached input
// and output.
func codexTokens(t TokenUse) int64 {
	return max(0, t.Input-t.CachedInput) + t.Output
}

// threadLog reads a session's log (rollout) file.
func (c Codex) threadLog(thread string) ([]byte, bool) {
	if thread == "" {
		return nil, false
	}
	logs, _ := filepath.Glob(filepath.Join(c.home(), "sessions", "*", "*", "*", "rollout-*"+thread+"*.jsonl"))
	if len(logs) == 0 {
		return nil, false
	}
	slices.Sort(logs)
	data, err := os.ReadFile(logs[len(logs)-1]) //nolint:gosec // G304: Codex's own session log for this thread
	return data, err == nil
}

// threadUsage reads the latest rate limits from a session's log.
func (c Codex) threadUsage(thread string) (Usage, bool) {
	data, ok := c.threadLog(thread)
	if !ok {
		return Usage{}, false
	}
	return lastRateLimits(data)
}

// lastTokenTotal finds the last total_token_usage in a session log: the
// tokens the thread has used so far, which Codex writes with each
// token_count event. Like rate_limits, it is found wherever it is nested.
func lastTokenTotal(data []byte) (TokenUse, bool) {
	var total TokenUse
	found := false
	for line := range strings.SplitSeq(string(data), "\n") {
		if !strings.Contains(line, `"total_token_usage"`) {
			continue
		}
		var v any
		if json.Unmarshal([]byte(line), &v) != nil {
			continue
		}
		raw := findKey(v, "total_token_usage")
		if raw == nil {
			continue
		}
		var u struct {
			Input     int64 `json:"input_tokens"`
			Cached    int64 `json:"cached_input_tokens"`
			Output    int64 `json:"output_tokens"`
			Reasoning int64 `json:"reasoning_output_tokens"`
		}
		if b, _ := json.Marshal(raw); json.Unmarshal(b, &u) == nil {
			total, found = TokenUse{Input: u.Input, CachedInput: u.Cached, Output: u.Output, Reasoning: u.Reasoning}, true
		}
	}
	return total, found
}

// codexWindow is one RateLimitWindow: used_percent is 0-100.
type codexWindow struct {
	UsedPercent   float64 `json:"used_percent"`
	WindowMinutes int64   `json:"window_minutes"`
	ResetsAt      int64   `json:"resets_at"`
	missing       bool
}

type codexLimits struct {
	Primary   *codexWindow `json:"primary"`
	Secondary *codexWindow `json:"secondary"`
	Reached   *string      `json:"rate_limit_reached_type"`
}

// lastRateLimits finds the last rate_limits object in a session log. The
// line layout around it has changed between Codex versions, so it is found
// wherever it is nested.
func lastRateLimits(data []byte) (Usage, bool) {
	var found *codexLimits
	var at time.Time
	for line := range strings.SplitSeq(string(data), "\n") {
		if !strings.Contains(line, `"rate_limits"`) {
			continue
		}
		var v any
		if json.Unmarshal([]byte(line), &v) != nil {
			continue
		}
		if raw := findKey(v, "rate_limits"); raw != nil {
			b, _ := json.Marshal(raw)
			var l codexLimits
			if json.Unmarshal(b, &l) == nil && (l.Primary != nil || l.Secondary != nil) {
				found = &l
				if m, ok := v.(map[string]any); ok {
					if ts, ok := m["timestamp"].(string); ok {
						at, _ = time.Parse(time.RFC3339Nano, ts)
					}
				}
			}
		}
	}
	if found == nil {
		return Usage{}, false
	}
	if at.IsZero() {
		at = time.Now()
	}
	var windows []codexWindow
	for _, w := range []*codexWindow{found.Primary, found.Secondary} {
		if w == nil {
			w = &codexWindow{missing: true}
		}
		windows = append(windows, *w)
	}
	u := usageFrom(windows, found.Reached != nil && *found.Reached != "", at)
	u.Source = "codex session log"
	return u, true
}

// usageFrom turns Codex's primary and secondary windows into the usage.
func usageFrom(windows []codexWindow, reached bool, at time.Time) Usage {
	u := Usage{Known: true, At: at, Rejected: reached}
	// Windows are told apart by length (the primary one is not always the
	// five-hour window); unknown lengths keep primary and secondary.
	for i, w := range windows {
		if w.missing {
			continue
		}
		used := w.UsedPercent / 100
		weekly := w.WindowMinutes >= 24*60 || (w.WindowMinutes == 0 && i == 1)
		if weekly {
			u.SevenDay, u.SevenDayResets = used, fromUnix(w.ResetsAt)
		} else {
			u.FiveHour, u.FiveHourResets = used, fromUnix(w.ResetsAt)
		}
		u.Rejected = u.Rejected || w.UsedPercent >= 100
	}
	return u
}

func findKey(v any, key string) any {
	switch t := v.(type) {
	case map[string]any:
		if r, ok := t[key]; ok && r != nil {
			return r
		}
		for _, k := range slices.Sorted(mapsKeys(t)) {
			if r := findKey(t[k], key); r != nil {
				return r
			}
		}
	case []any:
		for _, e := range t {
			if r := findKey(e, key); r != nil {
				return r
			}
		}
	}
	return nil
}

func mapsKeys(m map[string]any) func(func(string) bool) {
	return func(yield func(string) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}

// Codex plans. Their limits differ from Claude's, so they have their own
// tiers and cost history.
const (
	TierCodexPlus       Tier = "codex-plus"
	TierCodexPro        Tier = "codex-pro"
	TierCodexBusiness   Tier = "codex-business"
	TierCodexEnterprise Tier = "codex-enterprise"
)

// DetectTier reads the ChatGPT plan from the id token Codex keeps in
// auth.json (its claims only; the token is not verified or sent anywhere).
func (c Codex) DetectTier(string) Tier {
	if os.Getenv("CODEX_API_KEY") != "" || os.Getenv("OPENAI_API_KEY") != "" {
		return TierAPI
	}
	data, err := os.ReadFile(filepath.Join(c.home(), "auth.json")) //nolint:gosec // G304: Codex's own login file
	if err != nil {
		return TierUnknown
	}
	var v any
	if json.Unmarshal(data, &v) != nil {
		return TierUnknown
	}
	tok, _ := findKey(v, "id_token").(string)
	return codexTier(planFromToken(tok))
}

// planFromToken reads chatgpt_plan_type from a JWT's payload.
func planFromToken(tok string) string {
	parts := strings.Split(tok, ".")
	if len(parts) != 3 {
		return ""
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return ""
	}
	var claims map[string]any
	if json.Unmarshal(payload, &claims) != nil {
		return ""
	}
	plan, _ := findKey(claims, "chatgpt_plan_type").(string)
	return strings.ToLower(plan)
}

func codexTier(plan string) Tier {
	switch {
	case plan == "":
		return TierUnknown
	case strings.HasPrefix(plan, "pro"):
		return TierCodexPro
	case strings.HasPrefix(plan, "enterprise") || strings.HasPrefix(plan, "ent") || strings.HasPrefix(plan, "edu") || strings.HasPrefix(plan, "sci"):
		return TierCodexEnterprise
	case plan == "team" || strings.Contains(plan, "business"):
		return TierCodexBusiness
	case plan == "plus" || plan == "go" || plan == "free":
		return TierCodexPlus
	}
	return TierUnknown
}
