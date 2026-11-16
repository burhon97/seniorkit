package run

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// CodexModelInfo is one model the user's Codex offers, from the app
// server's model/list.
type CodexModelInfo struct {
	ID            string   `json:"id"`
	Model         string   `json:"model"`
	DisplayName   string   `json:"displayName,omitempty"`
	IsDefault     bool     `json:"isDefault,omitempty"`
	Hidden        bool     `json:"hidden,omitempty"`
	DefaultEffort string   `json:"defaultReasoningEffort,omitempty"`
	Efforts       []string `json:"supportedReasoningEfforts,omitempty"`
	// Superseded is true when Codex names a newer model to upgrade to.
	Superseded bool `json:"superseded,omitempty"`
}

// name is the id Codex takes with --model.
func (m CodexModelInfo) name() string {
	if m.Model != "" {
		return m.Model
	}
	return m.ID
}

// CodexInfo is what the Codex app server reports: the models, the usage
// left, and the plan. Each part may be missing on older Codex versions.
type CodexInfo struct {
	Models  []CodexModelInfo `json:"models,omitempty"`
	Usage   Usage            `json:"usage"`
	UsageOK bool             `json:"usageKnown"`
	Plan    string           `json:"plan,omitempty"`
}

// Effort levels Codex knows, weakest first. "ultra" also starts subagents,
// so SeniorKit never picks max or ultra by itself.
var codexEfforts = []string{"none", "minimal", "low", "medium", "high", "xhigh", "max", "ultra"}

func effortRank(e string) int { return slices.Index(codexEfforts, strings.ToLower(e)) }

// Discover asks the Codex app server (`codex app-server`, JSON-RPC over
// stdio, the interface Codex documents for clients) for the models, the
// usage left, and the plan. It uses no tokens.
func (c Codex) Discover(ctx context.Context) (*CodexInfo, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, c.Binary(), "app-server") //nolint:gosec // G204: the codex binary with a fixed argument
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start %s app-server: %w", c.Binary(), err)
	}
	defer func() {
		_ = in.Close()
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}()
	rpc := &rpcConn{w: in, sc: bufio.NewScanner(out)}
	rpc.sc.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	if _, err := rpc.call("initialize", map[string]any{"clientInfo": map[string]string{"name": "seniorkit", "title": "SeniorKit", "version": "1"}}); err != nil {
		return nil, fmt.Errorf("codex app-server: %w", err)
	}
	if err := rpc.notify("initialized", map[string]any{}); err != nil {
		return nil, err
	}
	info := &CodexInfo{}
	var cursor any
	for range 10 {
		params := map[string]any{"limit": 100, "includeHidden": false}
		if cursor != nil {
			params["cursor"] = cursor
		}
		res, err := rpc.call("model/list", params)
		if err != nil {
			break
		}
		page, next := parseModelList(res)
		info.Models = append(info.Models, page...)
		if next == nil {
			break
		}
		cursor = next
	}
	if res, err := rpc.call("account/rateLimits/read", map[string]any{}); err == nil {
		info.Usage, info.UsageOK = parseRateSnapshot(res, time.Now())
		info.Usage.Source = "codex"
		if p, ok := findKey(res, "planType").(string); ok {
			info.Plan = p
		}
	}
	if res, err := rpc.call("account/read", map[string]any{"refreshToken": false}); err == nil && info.Plan == "" {
		if p, ok := findKey(res, "planType").(string); ok {
			info.Plan = p
		}
	}
	if len(info.Models) == 0 && !info.UsageOK {
		return nil, errors.New("codex app-server reported no models and no usage")
	}
	return info, nil
}

// rpcConn is a JSON-RPC 2.0 connection over JSONL, without the "jsonrpc"
// field, as the Codex app server speaks it.
type rpcConn struct {
	w  io.Writer
	sc *bufio.Scanner
	id int
}

func (r *rpcConn) notify(method string, params any) error {
	b, _ := json.Marshal(map[string]any{"method": method, "params": params})
	_, err := r.w.Write(append(b, '\n'))
	return err
}

func (r *rpcConn) call(method string, params any) (any, error) {
	r.id++
	b, _ := json.Marshal(map[string]any{"id": r.id, "method": method, "params": params})
	if _, err := r.w.Write(append(b, '\n')); err != nil {
		return nil, err
	}
	for r.sc.Scan() {
		var msg struct {
			ID     *int            `json:"id"`
			Method string          `json:"method"`
			Result json.RawMessage `json:"result"`
			Error  *struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(r.sc.Bytes(), &msg) != nil || msg.ID == nil || *msg.ID != r.id || msg.Method != "" {
			continue // notifications and requests from the server
		}
		if msg.Error != nil {
			return nil, fmt.Errorf("%s: %s", method, msg.Error.Message)
		}
		var v any
		if err := json.Unmarshal(msg.Result, &v); err != nil {
			return nil, err
		}
		return v, nil
	}
	if err := r.sc.Err(); err != nil {
		return nil, err
	}
	return nil, fmt.Errorf("%s: the app server closed", method)
}

func parseModelList(res any) ([]CodexModelInfo, any) {
	m, _ := res.(map[string]any)
	var out []CodexModelInfo
	data, _ := m["data"].([]any)
	for _, d := range data {
		e, _ := d.(map[string]any)
		if e == nil {
			continue
		}
		info := CodexModelInfo{ID: str(e, "id"), Model: str(e, "model"), DisplayName: str(e, "displayName"),
			DefaultEffort: str(e, "defaultReasoningEffort")}
		info.IsDefault, _ = e["isDefault"].(bool)
		info.Hidden, _ = e["hidden"].(bool)
		info.Superseded = e["upgrade"] != nil
		efforts, _ := e["supportedReasoningEfforts"].([]any)
		for _, x := range efforts {
			switch v := x.(type) {
			case string:
				info.Efforts = append(info.Efforts, v)
			case map[string]any:
				if s := str(v, "reasoningEffort"); s != "" {
					info.Efforts = append(info.Efforts, s)
				}
			}
		}
		if info.name() != "" && !info.Hidden {
			out = append(out, info)
		}
	}
	next := m["nextCursor"]
	if s, ok := next.(string); ok && s == "" {
		next = nil
	}
	return out, next
}

func str(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if s, ok := m[k].(string); ok && s != "" {
			return s
		}
	}
	return ""
}

func num(m map[string]any, keys ...string) (float64, bool) {
	for _, k := range keys {
		if f, ok := m[k].(float64); ok {
			return f, true
		}
	}
	return 0, false
}

// parseRateSnapshot reads the app server's rate limits: a primary and a
// secondary window with the share used (0-100), their length in minutes,
// and when they reset (Unix seconds).
func parseRateSnapshot(res any, now time.Time) (Usage, bool) {
	snap, _ := findKey(res, "rateLimits").(map[string]any)
	if snap == nil {
		snap, _ = res.(map[string]any)
	}
	var windows []codexWindow
	found := false
	for _, k := range []string{"primary", "secondary"} {
		w, _ := snap[k].(map[string]any)
		if w == nil {
			windows = append(windows, codexWindow{missing: true})
			continue
		}
		used, ok := num(w, "usedPercent", "used_percent")
		if !ok {
			windows = append(windows, codexWindow{missing: true})
			continue
		}
		found = true
		mins, _ := num(w, "windowDurationMins", "windowMinutes", "window_minutes")
		reset, _ := num(w, "resetsAt", "resets_at")
		if reset > 1e11 { // milliseconds
			reset /= 1000
		}
		windows = append(windows, codexWindow{UsedPercent: used, WindowMinutes: int64(mins), ResetsAt: int64(reset)})
	}
	if !found {
		return Usage{}, false
	}
	reached := str(snap, "rateLimitReachedType", "rate_limit_reached_type") != ""
	return usageFrom(windows, reached, now), true
}

// CodexChoice is the model and reasoning effort a tier runs on in Codex.
type CodexChoice struct {
	Model  string `json:"model,omitempty"`  // empty: Codex's configured default
	Effort string `json:"effort,omitempty"` // empty: the model's default
	Note   string `json:"note,omitempty"`   // why it differs from what was asked
}

var lightModelRe = regexp.MustCompile(`(?i)\b(mini|nano|small|lite|light|fast|flash)\b|-mini\b|-nano\b`)

// chooseCodex resolves a tier to a model the user's Codex offers and an
// effort that model supports. The order for the model: the tier's model in
// .seniorkit/models.json, a smaller discovered model for light work (when
// codex.autoModel is on), codex.model, then Codex's default. The effort:
// the tier's effort, else low, medium, or high (codex.autoEffort), else the
// model's default; an effort the model does not support becomes the nearest
// weaker one it does.
func chooseCodex(t ModelTier, cfg Routing, info *CodexInfo) CodexChoice {
	cc := cfg.CodexCfg
	want := cc.Tiers[t]
	var ch CodexChoice
	switch {
	case want.Model != "":
		ch.Model = want.Model
	case cc.autoModel() && t == ModelLight && info != nil:
		if m := lightModel(info.Models); m != "" {
			ch.Model = m
		}
	}
	if ch.Model == "" {
		ch.Model = cc.Model
	}
	var model *CodexModelInfo
	if info != nil && len(info.Models) > 0 {
		if ch.Model != "" {
			if i := slices.IndexFunc(info.Models, func(m CodexModelInfo) bool { return m.name() == ch.Model || m.ID == ch.Model }); i >= 0 {
				model = &info.Models[i]
			} else {
				ch.Note = ch.Model + " is not available in your Codex, so it uses the default model"
				ch.Model = ""
			}
		}
		if model == nil {
			i := slices.IndexFunc(info.Models, func(m CodexModelInfo) bool { return m.IsDefault })
			if i < 0 {
				i = 0
			}
			model = &info.Models[i]
			ch.Model = model.name()
		}
	}
	effort := want.Effort
	if effort == "" && cc.autoEffort() {
		effort = map[ModelTier]string{ModelLight: "low", ModelStandard: "medium", ModelDeep: "high"}[t]
	}
	if effort == "" && model != nil {
		effort = model.DefaultEffort
	}
	if model != nil && len(model.Efforts) > 0 && effort != "" && !slices.Contains(model.Efforts, effort) {
		best := ""
		for _, e := range model.Efforts {
			if effortRank(e) >= 0 && effortRank(e) < effortRank(effort) && (best == "" || effortRank(e) > effortRank(best)) {
				best = e
			}
		}
		if best == "" { // nothing weaker: the weakest it has
			for _, e := range model.Efforts {
				if best == "" || effortRank(e) < effortRank(best) {
					best = e
				}
			}
		}
		note := fmt.Sprintf("%s does not support %s reasoning, so it uses %s", ch.Model, effort, best)
		ch.Note = strings.TrimPrefix(ch.Note+"; "+note, "; ")
		effort = best
	}
	ch.Effort = effort
	return ch
}

// lightModel is a smaller model the account offers besides the default,
// found by its name; none when the names do not say.
func lightModel(models []CodexModelInfo) string {
	for _, m := range models {
		if !m.IsDefault && !m.Superseded && (lightModelRe.MatchString(m.name()) || lightModelRe.MatchString(m.DisplayName)) {
			return m.name()
		}
	}
	return ""
}

// codexName is how users know a Codex choice.
func codexName(ch CodexChoice) string {
	switch {
	case ch.Model != "" && ch.Effort != "":
		return ch.Model + " (" + ch.Effort + " reasoning)"
	case ch.Model != "":
		return ch.Model
	case ch.Effort != "":
		return "your Codex model (" + ch.Effort + " reasoning)"
	}
	return "your Codex model"
}

// codexAllowed reports whether an agent of a task may run a model and
// effort: only what a tier up to the task's ceiling resolves to.
func codexAllowed(model, effort string, ceiling ModelTier, cfg Routing, info *CodexInfo) bool {
	for _, t := range ModelTiers {
		if t.Above(ceiling) {
			break
		}
		ch := chooseCodex(t, cfg, info)
		if ch.Model != "" && model != "" && ch.Model != model {
			continue
		}
		if effort == "" || ch.Effort == "" || effortRank(effort) <= effortRank(ch.Effort) {
			return true
		}
	}
	return false
}

// codexAgentModels reads the models and efforts Codex sessions working in
// dir used since a time, from Codex's session logs: each log starts with
// the session's folder and records the model of every turn. Spawned agents
// write their own logs, so this sees them too.
func (c Codex) codexAgentModels(dir string, since time.Time) [][2]string {
	want := canonical(dir)
	var out [][2]string
	seen := map[[2]string]bool{}
	for _, day := range []time.Time{since, time.Now()} {
		logs, _ := filepath.Glob(filepath.Join(c.home(), "sessions", day.Format("2006"), day.Format("01"), day.Format("02"), "rollout-*.jsonl"))
		for _, path := range logs {
			st, err := os.Stat(path)
			// Only logs this session wrote to: an earlier session's agents
			// were already handled.
			if err != nil || st.ModTime().Before(since) {
				continue
			}
			data, err := os.ReadFile(path) //nolint:gosec // G304: Codex's own session logs
			if err != nil {
				continue
			}
			mine := false
			for line := range strings.SplitSeq(string(data), "\n") {
				if line == "" {
					continue
				}
				var v any
				if json.Unmarshal([]byte(line), &v) != nil {
					continue
				}
				m, _ := v.(map[string]any)
				typ, _ := m["type"].(string)
				if ts, err := time.Parse(time.RFC3339Nano, str(m, "timestamp")); err == nil && ts.Before(since) && typ == "turn_context" {
					continue // a turn from before this session, in a resumed log
				}
				p, _ := m["payload"].(map[string]any)
				switch typ {
				case "session_meta":
					cwd, _ := p["cwd"].(string)
					mine = cwd != "" && canonical(cwd) == want
				case "turn_context":
					if !mine {
						continue
					}
					k := [2]string{str(p, "model"), str(p, "effort", "reasoning_effort")}
					if k[0] != "" && !seen[k] {
						seen[k] = true
						out = append(out, k)
					}
				}
			}
		}
		if since.Format("20060102") == time.Now().Format("20060102") {
			break
		}
	}
	return out
}

func canonical(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	return filepath.Clean(p)
}
