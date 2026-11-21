//go:build unix

package run

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakeCodex stands in for `codex exec --json`, like fakeClaude: it prints
// Codex's JSONL events and writes the usage into the session log under
// $CODEX_HOME/sessions, where Codex keeps it. Options come before `resume`.
const fakeCodex = `#!/bin/sh
st="$FAKE_STATE"
util=$(cat "$st/util" 2>/dev/null || echo 0.10)
# The app server: JSON-RPC over JSONL on stdin and stdout.
if [ "$1" = app-server ]; then
  [ -n "$FAKE_NO_APPSERVER" ] && exit 1
  models=$FAKE_MODELS
  [ -z "$models" ] && models='{"data":[{"id":"gpt-std","model":"gpt-std","displayName":"GPT Std","isDefault":true,"hidden":false,"defaultReasoningEffort":"medium","supportedReasoningEfforts":[{"reasoningEffort":"low","description":"fast"},{"reasoningEffort":"medium","description":"balanced"},{"reasoningEffort":"high","description":"deep"}]},{"id":"gpt-std-mini","model":"gpt-std-mini","displayName":"GPT Std Mini","isDefault":false,"hidden":false,"defaultReasoningEffort":"medium","supportedReasoningEfforts":[{"reasoningEffort":"low"},{"reasoningEffort":"medium"}]},{"id":"gpt-old","model":"gpt-old","hidden":true}],"nextCursor":null}'
  while IFS= read -r line; do
    id=$(printf '%s' "$line" | sed -n 's/^{"id":\([0-9]*\),.*/\1/p')
    method=$(printf '%s' "$line" | sed -n 's/.*"method":"\([^"]*\)".*/\1/p')
    [ -z "$id" ] && continue
    echo "$method" >> "$st/appserver"
    case "$method" in
      initialize) r='{"userAgent":"fake"}' ;;
      model/list) r=$models ;;
      account/rateLimits/read)
        if [ -n "$FAKE_NO_USAGE" ]; then printf '{"id":%s,"error":{"code":-32600,"message":"not signed in"}}\n' "$id"; continue; fi
        pct=$(awk "BEGIN{print $util*100}")
        r="{\"rateLimits\":{\"limitId\":\"codex\",\"primary\":{\"usedPercent\":$pct,\"windowDurationMins\":300,\"resetsAt\":4102444800},\"secondary\":{\"usedPercent\":10,\"windowDurationMins\":10080,\"resetsAt\":4102444800},\"planType\":\"plus\"}}" ;;
      account/read) r='{"account":{"type":"chatgpt","planType":"plus"},"requiresOpenaiAuth":true}' ;;
      *) r='{}' ;;
    esac
    printf '{"method":"note","params":{}}\n{"id":%s,"result":%s}\n' "$id" "$r"
  done
  exit 0
fi
resume=""; prompt=""; dirs=""; model=""; effort=""; sub=""
while [ $# -gt 0 ]; do
  case "$1" in
    exec|--json|--skip-git-repo-check) ;;
    --sandbox) shift ;;
    --model) shift; model="$1" ;;
    -c) shift
      case "$1" in
        model_reasoning_effort=*) effort=$(printf '%s' "${1#*=}" | tr -d '"') ;;
        agents.default_subagent_model=*) sub=$(printf '%s' "${1#*=}" | tr -d '"') ;;
      esac ;;
    --add-dir) shift; dirs="$dirs $1" ;;
    resume) shift; resume="$1" ;;
    *) prompt="$1" ;;
  esac
  shift
done
log() {
  d="$CODEX_HOME/sessions/2026/11/15"; mkdir -p "$d"
  pct=$(awk "BEGIN{print $2*100}")
  reached=null; [ "$3" = limit ] && reached='"rate_limit_reached"'
  printf '{"timestamp":"%s","type":"event_msg","payload":{"type":"token_count","info":null,"rate_limits":{"limit_id":"codex","primary":{"used_percent":%s,"window_minutes":300,"resets_at":4102444800},"secondary":{"used_percent":10,"window_minutes":10080,"resets_at":4102444800},"rate_limit_reached_type":%s}}}\n' "$(date -u +%Y-%m-%dT%H:%M:%S.999Z)" "$pct" "$reached" >> "$d/rollout-2026-11-15T10-00-00-$1.jsonl"
}
# toklog <thread> <input tokens>: the running total Codex writes to the log.
toklog() {
  d="$CODEX_HOME/sessions/2026/11/15"; mkdir -p "$d"
  printf '{"timestamp":"x","type":"event_msg","payload":{"type":"token_count","info":{"total_token_usage":{"input_tokens":%s,"cached_input_tokens":0,"output_tokens":10,"reasoning_output_tokens":0,"total_tokens":%s},"last_token_usage":{"input_tokens":1,"cached_input_tokens":0,"output_tokens":1}},"rate_limits":null}}\n' "$2" "$2" >> "$d/rollout-2026-11-15T10-00-00-$1.jsonl"
}
if [ "$prompt" = "Reply with OK." ]; then
  echo '{"type":"thread.started","thread_id":"probe"}'
  [ -z "$FAKE_NO_USAGE" ] && log probe "$util"
  echo '{"type":"turn.completed","usage":{"input_tokens":10,"cached_input_tokens":0,"output_tokens":2}}'
  exit 0
fi
# Never touch anything outside the test's own folder.
root=$(cd "$(dirname "$st")" && pwd -P)
case "$(pwd -P)" in "$root"/*) ;; *) echo "fake codex: refusing to run in $(pwd -P)" >&2; exit 3 ;; esac
id=$(printf '%s' "$prompt" | grep -o 'T-[0-9]*' | head -1)
[ -n "$resume" ] && id=${resume#th-}
thread="th-$id"
echo "{\"type\":\"thread.started\",\"thread_id\":\"$thread\"}"
echo "$id port=$PORT resume=$resume dirs=$dirs skill=$(printf '%s' "$prompt" | grep -c 'seniorkit-build') model=$model effort=$effort sub=$sub" >> "$st/calls"
[ -z "$resume" ] && printf '%s\n' "$prompt" > "$st/prompt-$id"
printf '%s %s\n' "$SENIORKIT_MAP" "$SENIORKIT_MAP_COMMIT" > "$st/map-$id"
mode=$(eval echo "\${FAKE_$(echo "$id" | tr - _):-ok}")
if [ "$mode" = rogue ] && [ -z "$resume" ]; then
  # A spawned agent picks a bigger model by itself; its own session log says so.
  d="$CODEX_HOME/sessions/$(date +%Y/%m/%d)"; mkdir -p "$d"
  printf '{"timestamp":"x","type":"session_meta","payload":{"id":"sub-%s","cwd":"%s"}}\n{"timestamp":"x","type":"turn_context","payload":{"cwd":"%s","model":"gpt-std","effort":"high"}}\n' "$id" "$PWD" "$PWD" > "$d/rollout-sub-$id.jsonl"
fi
if [ "$mode" = needsmodel ] && ! printf '%s' "$prompt" | grep -q "approved\|declined"; then
  printf '%s\n' '{"type":"item.completed","item":{"id":"i1","type":"agent_message","text":"NEEDS-MODEL: deep: the sync design needs more reasoning"}}'
  echo '{"type":"turn.completed","usage":{"input_tokens":100,"cached_input_tokens":0,"output_tokens":50,"reasoning_output_tokens":20}}'
  exit 0
fi
if [ "$mode" = decide ] && ! printf '%s' "$prompt" | grep -q "The user decided"; then
  printf '%s\n' '{"type":"item.completed","item":{"id":"i1","type":"agent_message","text":"Half done.\nNEEDS-DECISION: Stripe or cash? I recommend cash."}}'
  echo '{"type":"turn.completed","usage":{"input_tokens":100,"cached_input_tokens":0,"output_tokens":50}}'
  exit 0
fi
if [ "$mode" = limit ] && [ ! -f "$st/limited-$id" ]; then
  touch "$st/limited-$id"; log "$thread" 1 limit
  echo '{"type":"turn.failed","error":{"message":"You'"'"'ve hit your usage limit. Try again later."}}'
  exit 1
fi
if [ "$mode" = tokens ] && [ ! -f "$st/tokens-$id" ]; then
  # A runaway session: the log shows the tokens long before the turn ends.
  touch "$st/tokens-$id"; toklog "$thread" 5000000
  sleep 20
fi
sleep "${FAKE_SLEEP:-1}"
mkdir -p .seniorkit-tmp && echo log > .seniorkit-tmp/dev.log
echo "$id" > "work-$id.txt"
[ "$mode" = secret ] && printf 'const key = "%s%s"\n' AKIA Q3ZJ7W2KXN4RT5PL > "config-$id.go"
perl -pi -e "s/^- \\[ \\] \\*\\*$id\\*\\*/- [x] **$id**/" plan/01-mvp.md
git add -A && git commit -qm "$id: done"
new=$(awk "BEGIN{print $util+0.1}"); echo "$new" > "$st/util"
log "$thread" "$new"
echo '{"type":"item.started","item":{"id":"c1","type":"command_execution","command":"npm test","status":"in_progress"}}'
echo "{\"type\":\"item.completed\",\"item\":{\"id\":\"m1\",\"type\":\"agent_message\",\"text\":\"$id built.\"}}"
if [ "$mode" = bigturn ]; then
  echo '{"type":"turn.completed","usage":{"input_tokens":5000000,"cached_input_tokens":0,"output_tokens":10}}'; exit 0
fi
echo '{"type":"turn.completed","usage":{"input_tokens":1200,"cached_input_tokens":200,"output_tokens":300,"reasoning_output_tokens":120}}'
`

func newCodexFixture(t *testing.T, plan string) *fixture {
	t.Helper()
	f := newFixture(t, plan)
	tmp := filepath.Dir(f.dir)
	bin := filepath.Join(tmp, "codex")
	if err := os.WriteFile(bin, []byte(fakeCodex), 0o755); err != nil {
		t.Fatal(err)
	}
	skill := filepath.Join(tmp, ".agents", "skills", "seniorkit-build", "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(skill), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(skill, []byte("---\nname: seniorkit-build\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(tmp, "codex-home")
	t.Setenv("CODEX_HOME", home)
	t.Setenv("CODEX_API_KEY", "")
	t.Setenv("OPENAI_API_KEY", "")
	f.opts.Agent = Codex{Bin: bin, Home: home}
	return f
}

func TestCodexRunParallelAndMerge(t *testing.T) {
	f := newCodexFixture(t, threeTasks)
	rep := f.run(t)
	if s := statuses(rep); s["T-1"] != StatusMerged || s["T-2"] != StatusMerged || s["T-3"] != StatusMerged {
		t.Fatalf("statuses %v\n%s", s, f.progress.String())
	}
	if rep.Agent != "codex" || !rep.Capacity.AIKnown {
		t.Errorf("agent %q, usage known %v", rep.Agent, rep.Capacity.AIKnown)
	}
	log := f.progress.String()
	if i, j := strings.Index(log, "T-2 About page: started"), strings.Index(log, "T-1 Contact page: merged"); i < 0 || j < 0 || i > j {
		t.Errorf("T-1 and T-2 did not run in parallel:\n%s", log)
	}
	if got := f.git(t, "log", "--format=%s"); strings.Count(got, ": done") != 3 || strings.Contains(got, "Merge") {
		t.Errorf("history:\n%s", got)
	}
	calls, _ := os.ReadFile(filepath.Join(f.state, "calls"))
	gitDir := f.git(t, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if !strings.Contains(string(calls), "dirs= "+gitDir) || strings.Contains(string(calls), "skill=0") || !strings.Contains(string(calls), "port=310") {
		t.Errorf("each task must get the git folder %s, the build skill, and a port:\n%s", gitDir, calls)
	}
	// Tokens from turn.completed (uncached input and output) and the usage
	// from the session logs (a 0.1 step per task) were both measured.
	for _, task := range rep.Tasks {
		if task.Tokens != 1300 {
			t.Errorf("%s tokens %d, want 1300", task.ID, task.Tokens)
		}
	}
	if h := LoadHistory(filepath.Join(f.opts.ConfigDir, "run-history.json")); !h.EstimateModel("codex", TierCodexPlus, "S", ModelLight).Measured {
		t.Errorf("no cost learned: %+v", h)
	}
}

func TestCodexRunDecisionAndLimit(t *testing.T) {
	f := newCodexFixture(t, threeTasks)
	t.Setenv("FAKE_T_1", "decide")
	t.Setenv("FAKE_T_2", "limit")
	rep := f.run(t)
	s := statuses(rep)
	if s["T-1"] != StatusDecision || s["T-2"] != StatusMerged {
		t.Fatalf("statuses %v\n%s", s, f.progress.String())
	}
	var q string
	for _, task := range rep.Tasks {
		if task.ID == "T-1" {
			q = task.Message
		}
	}
	if !strings.Contains(q, "Stripe or cash") {
		t.Errorf("question %q", q)
	}
	// T-2 hit the limit, waited for the reset, and resumed its own session.
	calls, _ := os.ReadFile(filepath.Join(f.state, "calls"))
	if !strings.Contains(string(calls), "T-2 port=") || !strings.Contains(string(calls), "resume=th-T-2") {
		t.Errorf("T-2 was not resumed:\n%s", calls)
	}
	// The answer continues T-1 in its session.
	f.opts.Decisions = map[string]string{"T-1": "cash"}
	rep = f.run(t)
	if s := statuses(rep); s["T-1"] != StatusMerged || s["T-3"] != StatusMerged {
		t.Fatalf("after the decision: %v\n%s", s, f.progress.String())
	}
	calls, _ = os.ReadFile(filepath.Join(f.state, "calls"))
	if !strings.Contains(string(calls), "resume=th-T-1") {
		t.Errorf("T-1 not resumed:\n%s", calls)
	}
}

func TestCodexRunNeedsSkills(t *testing.T) {
	f := newCodexFixture(t, threeTasks)
	if err := os.RemoveAll(filepath.Join(filepath.Dir(f.dir), ".agents")); err != nil {
		t.Fatal(err)
	}
	if _, err := Run(t.Context(), f.opts); err == nil || !strings.Contains(err.Error(), "seniorkit setup") {
		t.Fatalf("got %v", err)
	}
}

// A task that commits a secret is not merged, even when the session ran
// without SeniorKit's hooks.
func TestCodexRunBlocksSecret(t *testing.T) {
	f := newCodexFixture(t, threeTasks)
	t.Setenv("FAKE_T_2", "secret")
	rep := f.run(t)
	s := statuses(rep)
	if s["T-2"] != StatusChecks || s["T-1"] != StatusMerged {
		t.Fatalf("statuses %v\n%s", s, f.progress.String())
	}
	for _, task := range rep.Tasks {
		if task.ID == "T-2" && (!strings.Contains(task.Message, "secret") || strings.Contains(task.Message, "Q3ZJ7W2KXN4RT5PL")) {
			t.Errorf("message %q", task.Message)
		}
	}
	if got := f.git(t, "log", "--format=%s"); strings.Contains(got, "T-2") {
		t.Errorf("T-2 landed:\n%s", got)
	}
	if out := f.git(t, "branch", "--list", "seniorkit/*"); !strings.Contains(out, "T-2") {
		t.Errorf("T-2's branch must be kept: %q", out)
	}
}

// A Codex session far over its token estimate is stopped while it runs,
// from the running total in its log; on "continue" it goes on with a fresh
// allowance, and the tokens already counted are not counted again.
func TestCodexTokenBudgetStopsRunaway(t *testing.T) {
	f := newCodexFixture(t, threeTasks)
	agent := f.opts.Agent.(Codex)
	agent.Poll = 200 * time.Millisecond
	f.opts.Agent = agent
	t.Setenv("FAKE_T_2", "tokens")
	start := time.Now()
	rep := f.run(t)
	tr := taskRun(rep, "T-2")
	if tr.Status != StatusDecision || !strings.Contains(tr.Message, "5.0M tokens") || time.Since(start) > 15*time.Second {
		t.Fatalf("T-2 %s %q after %s\n%s", tr.Status, tr.Message, time.Since(start), f.progress.String())
	}
	f.opts.Decisions = map[string]string{"T-2": "continue"}
	rep = f.run(t)
	if tr := taskRun(rep, "T-2"); tr.Status != StatusMerged || tr.BudgetStops != 1 || tr.Tokens > 5_100_000 {
		t.Fatalf("after continue: %+v\n%s", tr, f.progress.String())
	}
}

// A Codex task that finished is merged even when its turn used more than
// the budget: the work is done and paid for.
func TestCodexFinishedOverBudgetIsMerged(t *testing.T) {
	f := newCodexFixture(t, threeTasks)
	t.Setenv("FAKE_T_2", "bigturn")
	rep := f.run(t)
	if tr := taskRun(rep, "T-2"); tr.Status != StatusMerged || tr.Tokens < 5_000_000 {
		t.Fatalf("T-2: %+v\n%s", tr, f.progress.String())
	}
}

func TestLastTokenTotal(t *testing.T) {
	log := `{"type":"event_msg","payload":{"type":"token_count","info":null,"rate_limits":{}}}
{"type":"event_msg","payload":{"type":"token_count","info":{"total_token_usage":{"input_tokens":100,"cached_input_tokens":40,"output_tokens":7,"reasoning_output_tokens":3}}}}
not json "total_token_usage"
{"type":"event_msg","payload":{"type":"token_count","info":{"total_token_usage":{"input_tokens":900,"cached_input_tokens":400,"output_tokens":70,"reasoning_output_tokens":30}}}}
`
	got, ok := lastTokenTotal([]byte(log))
	if want := (TokenUse{Input: 900, CachedInput: 400, Output: 70, Reasoning: 30}); !ok || got != want || codexTokens(got) != 570 {
		t.Fatalf("got %+v %v", got, ok)
	}
	if _, ok := lastTokenTotal([]byte(`{"type":"turn_context"}`)); ok {
		t.Fatal("found a total in a log without one")
	}
}
