//go:build unix

package run

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/burhon97/seniorkit/cli/internal/detect"
	"github.com/burhon97/seniorkit/cli/internal/hook"
	skstate "github.com/burhon97/seniorkit/cli/internal/state"
)

// fakeClaude stands in for Claude Code. The probe reports the usage in
// $FAKE_STATE/util; a task (its id from the prompt, or the worktree name when
// resumed) writes a file, ticks itself in the plan, commits, and adds 0.1 to
// the usage. FAKE_T_<n> changes one task: "decide" stops on a question,
// "limit" hits the usage limit once, "conflict" writes a shared file.
const fakeClaude = `#!/bin/sh
prompt="$2"
st="$FAKE_STATE"
util=$(cat "$st/util" 2>/dev/null || echo 0.10)
emit() { printf '{"type":"rate_limit_event","rate_limit_info":{"status":"%s","unifiedWindows":{"five_hour":{"utilization":%s,"resetsAt":4102444800,"status":"%s"},"seven_day":{"utilization":0.10,"resetsAt":4102444800,"status":"allowed"}}}}\n' "$1" "$2" "$1"; }
if [ "$prompt" = "Reply with OK." ]; then
  [ -n "$FAKE_COMMANDS" ] && echo "{\"type\":\"system\",\"subtype\":\"init\",\"slash_commands\":[$FAKE_COMMANDS]}"
  [ -z "$FAKE_NO_USAGE" ] && emit allowed "$util"; echo '{"type":"result","is_error":false,"result":"OK"}'; exit 0; fi
# Never touch anything outside the test's own folder.
root=$(cd "$(dirname "$st")" && pwd -P)
case "$(pwd -P)" in "$root"/*) ;; *) echo "fake claude: refusing to run in $(pwd -P)" >&2; exit 3 ;; esac
id=$(printf '%s' "$prompt" | grep -o 'T-[0-9]*' | head -1)
[ -z "$id" ] && id=$(basename "$PWD")
echo "{\"type\":\"system\",\"subtype\":\"init\",\"session_id\":\"sess-$id\"}"
model=; fb=; prev=
for a in "$@"; do case "$prev" in --model) model="$a";; --fallback-model) fb="$a";; esac; prev="$a"; done
echo "$id port=$PORT resume=$(printf '%s' "$*" | grep -c -- --resume) model=$model fallback=$fb sub=$CLAUDE_CODE_SUBAGENT_MODEL force=$CLAUDE_CODE_SUBAGENT_MODEL_FORCE db=$DATABASE_URL devdb=$(cat dev.db 2>/dev/null)" >> "$st/calls"
printf '%s\n' "$prompt" > "$st/prompt-$id"
printf '%s %s\n' "$SENIORKIT_MAP" "$SENIORKIT_MAP_COMMIT" > "$st/map-$id"
mode=$(eval echo "\${FAKE_$(echo "$id" | tr - _):-ok}")
if [ "$mode" = decide ] && ! printf '%s' "$prompt" | grep -q "The user decided"; then
  printf '%s\n' '{"type":"result","is_error":false,"result":"Half done.\nNEEDS-DECISION: Stripe or cash? I recommend cash."}'; exit 0
fi
if [ "$mode" = needsmodel ] && ! printf '%s' "$prompt" | grep -q "approved\|declined"; then
  printf '%s\n' '{"type":"result","is_error":false,"result":"Tried the slot algorithm twice.\nNEEDS-MODEL: opus: the scheduling algorithm needs deeper reasoning"}'; exit 0
fi
if [ "$mode" = askagain ] && ! printf '%s' "$prompt" | grep -q "approved"; then
  printf '%s\n' '{"type":"result","is_error":false,"result":"NEEDS-MODEL: opus: still too hard"}'; exit 0
fi
if [ "$mode" = nomodel ] && [ "$model" = opus ]; then
  echo '{"type":"result","is_error":true,"result":"API Error: the model claude-opus is not available on your plan"}'; exit 1
fi
if [ "$mode" = transient ] && [ ! -f "$st/transient-$id" ]; then
  touch "$st/transient-$id"; echo '{"type":"result","is_error":true,"result":"API Error: 529 Overloaded"}'; exit 1
fi
if [ "$mode" = tokens ] && [ ! -f "$st/tokens-$id" ]; then
  touch "$st/tokens-$id"
  # The long sleep starts first, so the stop never lands while it is forked.
  (sleep 1; echo '{"type":"assistant","message":{"id":"big","usage":{"input_tokens":5000000,"output_tokens":10,"cache_creation_input_tokens":0}}}') &
  sleep 20
fi
if [ "$mode" = limit ] && [ ! -f "$st/limited-$id" ]; then
  touch "$st/limited-$id"; emit rejected 1; echo '{"type":"result","is_error":true,"result":"Claude AI usage limit reached"}'; exit 1
fi
echo '{"type":"assistant","message":{"id":"m1","usage":{"input_tokens":100,"output_tokens":50,"cache_creation_input_tokens":10}}}'
echo '{"type":"assistant","message":{"id":"m1","usage":{"input_tokens":100,"output_tokens":50,"cache_creation_input_tokens":10}}}'
sleep "${FAKE_SLEEP:-1}"
mkdir -p .seniorkit-tmp && echo log > .seniorkit-tmp/dev.log
file="work-$id.txt"; [ "$mode" = conflict ] && file=shared.txt
[ "$mode" = symref ] && trap 'git symbolic-ref "refs/heads/seniorkit/run/$id" refs/heads/feature' EXIT
echo "$id" > "$file"
perl -pi -e "s/^- \\[ \\] \\*\\*$id\\*\\*/- [x] **$id**/" plan/01-mvp.md
git add -A && git commit -qm "$id: done"
new=$(awk "BEGIN{print $util+0.1}"); echo "$new" > "$st/util"
emit allowed "$new"
echo "{\"type\":\"result\",\"is_error\":false,\"result\":\"$id built.\"}"
`

type fixture struct {
	dir, state string
	opts       Options
	progress   *syncBuffer
	verified   int
	clock      time.Time
}

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func newFixture(t *testing.T, plan string) *fixture {
	t.Helper()
	for _, tool := range []string{"git", "perl", "awk"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s not installed", tool)
		}
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_AUTHOR_NAME", "T")
	t.Setenv("GIT_AUTHOR_EMAIL", "t@example.com")
	t.Setenv("GIT_COMMITTER_NAME", "T")
	t.Setenv("GIT_COMMITTER_EMAIL", "t@example.com")
	t.Setenv("ANTHROPIC_API_KEY", "")
	tmp := t.TempDir()
	f := &fixture{dir: filepath.Join(tmp, "app"), state: filepath.Join(tmp, "fake"), progress: &syncBuffer{}, clock: time.Now()}
	for _, d := range []string{filepath.Join(f.dir, "plan"), filepath.Join(f.dir, ".seniorkit"), f.state} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	files := map[string]string{
		"plan/README.md":             "# Plan\n",
		"plan/01-mvp.md":             plan,
		".seniorkit/state.json":      `{"schemaVersion":1,"packs":[{"id":"go","version":"1"}],"facets":{"language":["go"]},"files":{}}`,
		".gitignore":                 ".env*\n",
		".env.local":                 "SECRET=local-only\n",
		"main.go":                    "package main\n\nfunc main() {}\n",
		filepath.Join(tmp, "claude"): fakeClaude,
	}
	for name, body := range files {
		path := name
		if !filepath.IsAbs(name) {
			path = filepath.Join(f.dir, name)
		}
		if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"add", "-A"}, {"commit", "-qm", "start"}} {
		if out, err := exec.Command("git", append([]string{"-C", f.dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	t.Setenv("FAKE_STATE", f.state)
	f.opts = Options{
		Dir: f.dir, Max: 2, Claude: Claude{Bin: filepath.Join(tmp, "claude")},
		CacheDir: filepath.Join(tmp, "cache"), ConfigDir: filepath.Join(tmp, "config"), Home: tmp,
		Progress: f.progress, Wait: true,
		// The real graphify must never run in tests; code map tests set a fake.
		Graphify: filepath.Join(tmp, "no-graphify"),
		Now:      func() time.Time { return f.clock },
		Sleep:    func(_ context.Context, d time.Duration) error { f.clock = f.clock.Add(d); return nil },
		Verify: func(context.Context, string) hook.Result {
			f.verified++
			return hook.Result{}
		},
		Machine: func(context.Context) Machine { return roomy },
	}
	return f
}

func (f *fixture) run(t *testing.T) *Report {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	rep, err := Run(ctx, f.opts)
	if err != nil {
		t.Fatalf("run: %v\n%s", err, f.progress.String())
	}
	return rep
}

func (f *fixture) git(t *testing.T, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", f.dir}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func statuses(rep *Report) map[string]TaskStatus {
	out := map[string]TaskStatus{}
	for _, t := range rep.Tasks {
		out[t.ID] = t.Status
	}
	return out
}

const threeTasks = `# Phase 1

- [ ] **T-1** Contact page
  - Depends on: none
  - Size: S
- [ ] **T-2** About page
  - Depends on: none
  - Size: S
- [ ] **T-3** Footer links
  - Depends on: T-1
  - Size: S
`

func TestRunParallelAndMerge(t *testing.T) {
	f := newFixture(t, threeTasks)
	rep := f.run(t)
	if s := statuses(rep); s["T-1"] != StatusMerged || s["T-2"] != StatusMerged || s["T-3"] != StatusMerged {
		t.Fatalf("statuses %v\n%s", s, f.progress.String())
	}
	// T-1 and T-2 ran together; T-3 waited for T-1.
	log := f.progress.String()
	if i, j := strings.Index(log, "T-2 About page: started"), strings.Index(log, "T-1 Contact page: merged"); i < 0 || j < 0 || i > j {
		t.Errorf("T-1 and T-2 did not run in parallel:\n%s", log)
	}
	if i, j := strings.Index(log, "T-3 Footer links: started"), strings.Index(log, "T-1 Contact page: merged"); i < j {
		t.Errorf("T-3 started before its dependency merged:\n%s", log)
	}
	// Linear history: one checkpoint per task, so /seniorkit:build undo works.
	if got := f.git(t, "log", "--format=%s"); strings.Count(got, ": done") != 3 || strings.Contains(got, "Merge") {
		t.Errorf("history:\n%s", got)
	}
	if got := f.git(t, "status", "--porcelain"); got != "" {
		t.Errorf("checkout not clean: %s", got)
	}
	plan, _ := os.ReadFile(filepath.Join(f.dir, "plan/01-mvp.md"))
	if strings.Count(string(plan), "- [x]") != 3 {
		t.Errorf("plan not ticked:\n%s", plan)
	}
	if f.verified != 3 {
		t.Errorf("checks ran %d times after merges, want 3", f.verified)
	}
	if got := f.git(t, "log", "--name-only", "--format="); strings.Contains(got, ".seniorkit-tmp") {
		t.Errorf("a scratch file was committed:\n%s", got)
	}
	if got := f.git(t, "branch", "--list", "seniorkit/*"); got != "" {
		t.Errorf("task branches left: %s", got)
	}
	calls, _ := os.ReadFile(filepath.Join(f.state, "calls"))
	if !strings.Contains(string(calls), "port=310") {
		t.Errorf("no port given: %s", calls)
	}
	// What the tasks cost was learned for next time.
	if h := LoadHistory(filepath.Join(f.opts.ConfigDir, "run-history.json")); !h.EstimateModel("claude", TierUnknown, "S", ModelLight).Measured {
		t.Errorf("no cost learned: %+v", h)
	}
}

func TestRunConflictKeepsBranch(t *testing.T) {
	f := newFixture(t, threeTasks)
	t.Setenv("FAKE_T_1", "conflict")
	t.Setenv("FAKE_T_2", "conflict")
	rep := f.run(t)
	s := statuses(rep)
	if s["T-1"] == s["T-2"] || (s["T-1"] != StatusConflict && s["T-2"] != StatusConflict) {
		t.Fatalf("want one merged and one conflict, got %v\n%s", s, f.progress.String())
	}
	lost := "T-2"
	if s["T-1"] == StatusConflict {
		lost = "T-1"
	}
	if got := f.git(t, "branch", "--list", "seniorkit/run/"+lost); got == "" {
		t.Error("the conflicting task's branch must be kept")
	}
	if got := f.git(t, "status", "--porcelain"); got != "" {
		t.Errorf("checkout not clean after a conflict: %s", got)
	}
}

func TestRunDecisionThenResume(t *testing.T) {
	f := newFixture(t, threeTasks)
	t.Setenv("FAKE_T_2", "decide")
	rep := f.run(t)
	if s := statuses(rep); s["T-2"] != StatusDecision || s["T-1"] != StatusMerged || s["T-3"] != StatusMerged {
		t.Fatalf("statuses %v\n%s", s, f.progress.String())
	}
	var q string
	for _, tr := range rep.Tasks {
		if tr.ID == "T-2" {
			q = tr.Message
		}
	}
	if !strings.Contains(q, "Stripe or cash?") {
		t.Errorf("question not reported: %q", q)
	}
	// The user answers; the next run continues the same session.
	f.opts.Decisions = map[string]string{"T-2": "cash"}
	rep = f.run(t)
	if s := statuses(rep); s["T-2"] != StatusMerged {
		t.Fatalf("after the decision: %v\n%s", s, f.progress.String())
	}
	calls, _ := os.ReadFile(filepath.Join(f.state, "calls"))
	if !strings.Contains(string(calls), "T-2 port=") || !strings.Contains(string(calls), "resume=1") {
		t.Errorf("T-2 was not resumed: %s", calls)
	}
}

func TestRunPausesAtLimitAndResumes(t *testing.T) {
	f := newFixture(t, threeTasks)
	t.Setenv("FAKE_T_1", "limit")
	rep := f.run(t)
	if s := statuses(rep); s["T-1"] != StatusMerged || s["T-2"] != StatusMerged || s["T-3"] != StatusMerged {
		t.Fatalf("statuses %v\n%s", s, f.progress.String())
	}
	log := f.progress.String()
	for _, want := range []string{"T-1 Contact page: paused", "waiting for the usage limit to reset"} {
		if !strings.Contains(log, want) {
			t.Errorf("progress lacks %q:\n%s", want, log)
		}
	}
}

func TestRunRefusesDirtyCheckout(t *testing.T) {
	f := newFixture(t, threeTasks)
	if err := os.WriteFile(filepath.Join(f.dir, "main.go"), []byte("package main\n// edit\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Run(context.Background(), f.opts); err == nil || !strings.Contains(err.Error(), "uncommitted changes") {
		t.Fatalf("want a refusal, got %v", err)
	}
}

func TestRunRefusesCheckoutWithoutDependencies(t *testing.T) {
	f := newFixture(t, threeTasks)
	state := `{"schemaVersion":1,"packs":[{"id":"typescript","version":"1"}],"facets":{"language":["typescript"],"package_manager":["npm"]},"files":{}}`
	for name, body := range map[string]string{".seniorkit/state.json": state, "package.json": `{"name":"app"}`, "package-lock.json": "{}"} {
		if err := os.WriteFile(filepath.Join(f.dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	f.git(t, "add", "-A")
	f.git(t, "commit", "-qm", "ts")
	_, err := Run(context.Background(), f.opts)
	if err == nil || !strings.Contains(err.Error(), "dependencies are not installed") || !strings.Contains(err.Error(), "npm ci") {
		t.Fatalf("want a refusal, got %v", err)
	}
	// No agent started, so no usage was spent.
	if _, err := os.Stat(filepath.Join(f.state, "calls")); err == nil {
		t.Error("an agent started")
	}
	// With node_modules (ignored by git, as usual) it goes ahead.
	if err := os.MkdirAll(filepath.Join(f.dir, "node_modules"), 0o755); err != nil {
		t.Fatal(err)
	}
	st, err := skstate.Load(f.dir)
	if err != nil {
		t.Fatal(err)
	}
	if missing := missingDeps([]detect.Workspace{{Facets: st.Facets}}, f.dir); len(missing) != 0 {
		t.Errorf("still missing: %v", missing)
	}
}

func TestPreviewSelectsWithinUsage(t *testing.T) {
	f := newFixture(t, threeTasks)
	if err := os.WriteFile(filepath.Join(f.state, "util"), []byte("0.55"), 0o644); err != nil {
		t.Fatal(err)
	}
	f.opts.Model = ModelStandard
	rep, err := Preview(context.Background(), f.opts)
	if err != nil {
		t.Fatal(err)
	}
	// 0.55 used, 0.25 per small task on the standard model of an unknown
	// (Pro-sized) plan: one fits.
	if !rep.Usage.Known || len(rep.Ready) != 2 || len(rep.Selection.Start) != 1 || rep.TierSource != "unknown" {
		t.Fatalf("preview %+v", rep)
	}
	if !strings.Contains(rep.Selection.Waiting["T-2"], "usage") {
		t.Errorf("T-2 should wait for usage: %v", rep.Selection.Waiting)
	}
	if _, err := os.Stat(filepath.Join(f.opts.CacheDir, "runs")); err == nil {
		entries, _ := os.ReadDir(filepath.Join(f.opts.CacheDir, "runs"))
		for _, e := range entries {
			if _, err := os.Stat(filepath.Join(f.opts.CacheDir, "runs", e.Name(), "worktrees")); err == nil {
				t.Error("preview must not create worktrees")
			}
		}
	}
}

// roomy is a computer with plenty of room for agents.
var roomy = Machine{OS: "test", Cores: 8, TotalRAM: 32 * gib, AvailRAM: 24 * gib, Pressure: PressureNormal, Load1: 0.5, CPUBusy: 0.5, FreeDisk: 100 * gib}

func TestRunCountsTokens(t *testing.T) {
	f := newFixture(t, threeTasks)
	rep := f.run(t)
	// Each task sends one assistant message twice (as Claude Code does for
	// several content blocks): counted once, 160 tokens.
	if rep.Tokens != 3*160 {
		t.Errorf("run tokens %d, want 480", rep.Tokens)
	}
	for _, tr := range rep.Tasks {
		if tr.Tokens != 160 {
			t.Errorf("%s tokens %d, want 160", tr.ID, tr.Tokens)
		}
	}
}

func TestMachineLimitsConcurrency(t *testing.T) {
	f := newFixture(t, threeTasks)
	// The usage left fits both small tasks, but the computer has room for one:
	// 5 GiB free, 2 GiB kept free, 1.5 GiB per agent... and 1 GiB more is not enough for two.
	tight := roomy
	tight.TotalRAM, tight.AvailRAM = 8*gib, 4*gib
	f.opts.Machine = func(context.Context) Machine { return tight }
	rep, err := Preview(context.Background(), f.opts)
	if err != nil {
		t.Fatal(err)
	}
	c := rep.Capacity
	if c.AI != 2 || c.Machine.Agents != 1 || c.Effective != 1 || c.Machine.LimitedBy != "memory" {
		t.Fatalf("capacity %+v", c)
	}
	if !strings.Contains(rep.Selection.Waiting["T-2"], "not enough free memory") {
		t.Errorf("T-2 should wait for memory: %v", rep.Selection.Waiting)
	}
	f.run(t)
	log := f.progress.String()
	if i, j := strings.Index(log, "T-2 About page: started"), strings.Index(log, "T-1 Contact page: merged"); i < j {
		t.Errorf("two agents ran on a machine with room for one:\n%s", log)
	}
}

func TestUnknownUsageIsConservative(t *testing.T) {
	plan := threeTasks + "- [ ] **T-4** Blog page\n  - Depends on: none\n  - Size: S\n"
	f := newFixture(t, plan)
	t.Setenv("FAKE_NO_USAGE", "1")
	f.opts.Max = 4
	rep, err := Preview(context.Background(), f.opts)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Usage.Known || rep.Capacity.AIKnown || len(rep.Selection.Start) != 2 {
		t.Fatalf("want 2 at most without usage: %+v", rep.Capacity)
	}
	if !strings.Contains(rep.Selection.Waiting["T-4"], "did not report your usage") {
		t.Errorf("reason: %v", rep.Selection.Waiting)
	}
}

func TestCriticalPressurePausesNewestAndResumes(t *testing.T) {
	f := newFixture(t, threeTasks)
	t.Setenv("FAKE_SLEEP", "3")
	f.opts.Tick = 50 * time.Millisecond
	var mu sync.Mutex
	calls := 0
	f.opts.Machine = func(context.Context) Machine {
		mu.Lock()
		defer mu.Unlock()
		calls++
		m := roomy
		if calls > 2 && calls < 8 { // critical shortly after both started
			m.Pressure = PressureCritical
		}
		return m
	}
	rep := f.run(t)
	if s := statuses(rep); s["T-1"] != StatusMerged || s["T-2"] != StatusMerged || s["T-3"] != StatusMerged {
		t.Fatalf("statuses %v\n%s", s, f.progress.String())
	}
	log := f.progress.String()
	if !strings.Contains(log, "T-2 About page: pausing, the computer is low on memory") || !strings.Contains(log, "T-2 About page: paused") {
		t.Fatalf("the newest task was not paused:\n%s", log)
	}
	calls2, _ := os.ReadFile(filepath.Join(f.state, "calls"))
	if !strings.Contains(string(calls2), "T-2 port=3101 resume=1") && !strings.Contains(string(calls2), "T-2 port=3102 resume=1") {
		t.Errorf("T-2 did not continue its session: %s", calls2)
	}
}

func TestAllowedToolsForC(t *testing.T) {
	got := allowedTools([]detect.Workspace{{Facets: detect.Facets{
		"language": {"c"}, "build": {"cmake", "make"}, "lint": {"clang-tidy"}, "format": {"clang-format"},
	}}})
	for _, want := range []string{"Bash(cc:*)", "Bash(cmake:*)", "Bash(ctest:*)", "Bash(make:*)", "Bash(clang-tidy:*)", "Bash(clang-format:*)"} {
		if !slices.Contains(got, want) {
			t.Errorf("missing %s in %v", want, got)
		}
	}
	for _, unwanted := range []string{"Bash(meson:*)", "Bash(cppcheck:*)"} {
		if slices.Contains(got, unwanted) {
			t.Errorf("unexpected %s", unwanted)
		}
	}
}

func TestAllowedToolsForCpp(t *testing.T) {
	got := allowedTools([]detect.Workspace{{Facets: detect.Facets{
		"language": {"cpp"}, "build": {"cmake"}, "lint": {"cppcheck"},
	}}})
	for _, want := range []string{"Bash(c++:*)", "Bash(clang++:*)", "Bash(cmake:*)", "Bash(ctest:*)", "Bash(cppcheck:*)"} {
		if !slices.Contains(got, want) {
			t.Errorf("missing %s in %v", want, got)
		}
	}
	for _, unwanted := range []string{"Bash(cc:*)", "Bash(make:*)"} {
		if slices.Contains(got, unwanted) {
			t.Errorf("unexpected %s", unwanted)
		}
	}
	mixed := allowedTools([]detect.Workspace{{Facets: detect.Facets{"language": {"c", "cpp"}, "build": {"make"}}}})
	for _, want := range []string{"Bash(cc:*)", "Bash(c++:*)", "Bash(make:*)"} {
		if !slices.Contains(mixed, want) {
			t.Errorf("mixed C/C++: missing %s in %v", want, mixed)
		}
	}
}

func TestAllowedToolsForReactNative(t *testing.T) {
	got := allowedTools([]detect.Workspace{{Facets: detect.Facets{
		"language": {"typescript"}, "framework": {"expo", "react", "react-native"}, "package_manager": {"pnpm"},
	}}})
	for _, want := range []string{"Bash(npx:*)", "Bash(pnpm:*)", "Bash(adb:*)", "Bash(xcrun:*)"} {
		if !slices.Contains(got, want) {
			t.Errorf("missing %s in %v", want, got)
		}
	}
	web := allowedTools([]detect.Workspace{{Facets: detect.Facets{"language": {"typescript"}, "framework": {"react"}}}})
	if slices.Contains(web, "Bash(adb:*)") {
		t.Errorf("a React web app allows adb: %v", web)
	}
}

func TestAllowedToolsForCsharp(t *testing.T) {
	for _, langs := range [][]string{{"csharp"}, {"csharp", "typescript"}} {
		got := allowedTools([]detect.Workspace{{Facets: detect.Facets{"language": langs}}})
		if !slices.Contains(got, "Bash(dotnet:*)") {
			t.Errorf("%v: missing Bash(dotnet:*) in %v", langs, got)
		}
	}
}

func TestAllowedToolsForRust(t *testing.T) {
	for _, langs := range [][]string{{"rust"}, {"rust", "typescript"}} {
		got := allowedTools([]detect.Workspace{{Facets: detect.Facets{"language": langs}}})
		if !slices.Contains(got, "Bash(cargo:*)") {
			t.Errorf("%v: missing Bash(cargo:*) in %v", langs, got)
		}
	}
}

const oneTask = `# Phase 1

- [ ] **T-1** Contact page
  - Depends on: none
  - Size: S
`

// Rolling back a merge whose checks fail keeps what the user changed in
// their checkout while the checks ran.
func TestRollbackKeepsUserEdits(t *testing.T) {
	f := newFixture(t, oneTask)
	f.opts.Verify = func(_ context.Context, root string) hook.Result {
		if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\n\n// mine\nfunc main() {}\n"), 0o644); err != nil {
			t.Error(err)
		}
		return hook.Result{Blocked: true, Reason: "tests fail"}
	}
	rep := f.run(t)
	if s := statuses(rep); s["T-1"] != StatusChecks || !strings.Contains(rep.Tasks[0].Message, "rolled back") {
		t.Fatalf("statuses %v: %s\n%s", s, rep.Tasks[0].Message, f.progress.String())
	}
	if got := f.git(t, "log", "--format=%s"); strings.Contains(got, "T-1") {
		t.Errorf("T-1 is still on the branch:\n%s", got)
	}
	if data, _ := os.ReadFile(filepath.Join(f.dir, "main.go")); !strings.Contains(string(data), "// mine") {
		t.Errorf("the user's edit was discarded: %q", data)
	}
}

// When the user changed a file the task also changed, or committed, the
// merge cannot be undone without losing their work: it stays, and the
// message says so.
func TestRollbackRefusesToDiscardWork(t *testing.T) {
	for name, edit := range map[string]func(*fixture){
		"same file": func(f *fixture) {
			if err := os.WriteFile(filepath.Join(f.dir, "work-T-1.txt"), []byte("mine\n"), 0o644); err != nil {
				t.Error(err)
			}
		},
		"commit": func(f *fixture) {
			if err := os.WriteFile(filepath.Join(f.dir, "mine.txt"), []byte("mine\n"), 0o644); err != nil {
				t.Error(err)
			}
			f.git(t, "add", "mine.txt")
			f.git(t, "commit", "-qm", "mine")
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t, oneTask)
			f.opts.Verify = func(context.Context, string) hook.Result {
				edit(f)
				return hook.Result{Blocked: true, Reason: "tests fail"}
			}
			rep := f.run(t)
			if s := statuses(rep); s["T-1"] != StatusChecks || !strings.Contains(rep.Tasks[0].Message, "could not be rolled back") {
				t.Fatalf("statuses %v: %s", s, rep.Tasks[0].Message)
			}
			if got := f.git(t, "log", "--format=%s"); !strings.Contains(got, "T-1") {
				t.Errorf("history was rewritten:\n%s", got)
			}
			if got := f.git(t, "grep", "-l", "mine", "--", "work-T-1.txt", "mine.txt"); got == "" {
				t.Error("the user's work was discarded")
			}
		})
	}
}

// A session that turns its task's branch into a symbolic ref to another of
// the user's branches gets nothing merged, and neither branch moves.
func TestSymbolicTaskRefIsRefused(t *testing.T) {
	f := newFixture(t, oneTask)
	f.git(t, "switch", "-qc", "feature")
	if err := os.WriteFile(filepath.Join(f.dir, "feature.txt"), []byte("mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	f.git(t, "add", "-A")
	f.git(t, "commit", "-qm", "my feature")
	f.git(t, "switch", "-q", "main")
	main, feature := f.git(t, "rev-parse", "main"), f.git(t, "rev-parse", "feature")
	t.Setenv("FAKE_T_1", "symref")
	rep := f.run(t)
	if s := statuses(rep); s["T-1"] != StatusFailed || !strings.Contains(rep.Tasks[0].Message, "symbolic ref") {
		t.Fatalf("statuses %v: %s\n%s", s, rep.Tasks[0].Message, f.progress.String())
	}
	if got := f.git(t, "rev-parse", "main"); got != main {
		t.Errorf("main moved:\n%s", f.git(t, "log", "--format=%s", "main"))
	}
	if got := f.git(t, "rev-parse", "feature"); got != feature {
		t.Errorf("feature moved:\n%s", f.git(t, "log", "--format=%s", "feature"))
	}
}

// A Codex run whose writable folders include the run's own refuses to start.
func TestCodexRunRefusesWritableStateFolder(t *testing.T) {
	f := newFixture(t, oneTask)
	f.opts.Agent = Codex{Bin: "codex", Writable: []string{f.opts.ConfigDir}}
	if _, err := Preview(t.Context(), f.opts); err == nil || !strings.Contains(err.Error(), "refusing to run") {
		t.Fatalf("err = %v", err)
	}
	f.opts.Agent = Codex{Bin: "codex", Writable: []string{t.TempDir()}}
	if _, err := Preview(t.Context(), f.opts); err != nil && strings.Contains(err.Error(), "refusing to run") {
		t.Fatalf("refused without an overlap: %v", err)
	}
}

// The run's status lives outside the cache folder where the worktrees are.
func TestRunStateIsOutsideTheCache(t *testing.T) {
	f := newFixture(t, oneTask)
	if s := statuses(f.run(t)); s["T-1"] != StatusMerged {
		t.Fatalf("statuses %v", s)
	}
	base, state := runDirs(f.opts, f.git(t, "rev-parse", "--show-toplevel"))
	if _, err := os.Stat(filepath.Join(state, "status.json")); err != nil {
		t.Errorf("no status in %s: %v", state, err)
	}
	if _, err := os.Stat(filepath.Join(base, "status.json")); err == nil {
		t.Errorf("status written to the cache folder %s", base)
	}
}

// A status left by an older version in the cache folder, which sessions
// could write, is read only for what it cannot misuse.
func TestLegacyStatusIsSanitized(t *testing.T) {
	f := newFixture(t, oneTask)
	base, _ := runDirs(f.opts, f.git(t, "rev-parse", "--show-toplevel"))
	old := Report{PID: os.Getpid(), Active: true, Tasks: []*TaskRun{
		{Task: Task{ID: "T-1"}, Status: StatusPaused, Branch: "main", Dir: "/", Start: "abc"},
		{Task: Task{ID: "../x"}, Status: StatusPaused, Dir: "/"},
	}}
	data, err := json.Marshal(old)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(base, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, "status.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	r, err := newRunner(t.Context(), f.opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.runs) != 1 || r.runs["T-1"] == nil {
		t.Fatalf("runs %v", r.runs)
	}
	got := r.runs["T-1"]
	if got.Branch != "seniorkit/run/T-1" || got.Dir != filepath.Join(base, "worktrees", "T-1") || got.Start != "" || got.Status != StatusPaused {
		t.Errorf("legacy task read as %+v", got)
	}
}

// When the user's branch moves during a run, and not by the run's own
// merges, nothing more is merged onto it: a session could have moved it.
func TestBranchMovedOutsideTheRunStopsMerges(t *testing.T) {
	f := newFixture(t, threeTasks)
	var moved string
	f.opts.Verify = func(context.Context, string) hook.Result {
		if moved == "" {
			if err := os.WriteFile(filepath.Join(f.dir, "elsewhere.txt"), []byte("x\n"), 0o644); err != nil {
				t.Error(err)
			}
			f.git(t, "add", "-A")
			f.git(t, "commit", "-qm", "moved outside the run")
			moved = f.git(t, "rev-parse", "HEAD")
		}
		return hook.Result{}
	}
	rep := f.run(t)
	merged, refused := 0, 0
	for _, task := range rep.Tasks {
		switch {
		case task.Status == StatusMerged:
			merged++
		case task.Status == StatusConflict && strings.Contains(task.Message, "moved while the run was going"):
			refused++
		}
	}
	if merged != 1 || refused == 0 {
		t.Fatalf("want one merged and the rest refused: %v\n%s", statuses(rep), f.progress.String())
	}
	if got := f.git(t, "rev-parse", "HEAD"); got != moved {
		t.Errorf("the branch moved again after the outside commit:\n%s", f.git(t, "log", "--format=%s"))
	}
}

// Ctrl-C while the checks run undoes the unchecked merge and leaves the
// task to be merged again on the next run.
func TestInterruptDuringChecksUndoesMerge(t *testing.T) {
	f := newFixture(t, oneTask)
	before := f.git(t, "rev-parse", "HEAD")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	f.opts.Verify = func(context.Context, string) hook.Result {
		cancel()
		return hook.Result{Blocked: true, Reason: "interrupted"}
	}
	if _, err := Run(ctx, f.opts); err == nil {
		t.Fatal("an interrupted run reported success")
	}
	if got := f.git(t, "rev-parse", "HEAD"); got != before {
		t.Fatalf("the unchecked merge is still on the branch:\n%s\n%s", f.git(t, "log", "--format=%s"), f.progress.String())
	}
	if out := f.progress.String(); !strings.Contains(out, "T-1 Contact page: paused") {
		t.Errorf("want T-1 paused:\n%s", out)
	}
	f.opts.Verify = func(context.Context, string) hook.Result { return hook.Result{} }
	if s := statuses(f.run(t)); s["T-1"] != StatusMerged {
		t.Fatalf("next run: %v\n%s", s, f.progress.String())
	}
}

// Without SeniorKit's plugin a session would read "/seniorkit:build T-1" as
// plain text: the run says so before it starts anything.
func TestRunNeedsThePlugin(t *testing.T) {
	f := newFixture(t, oneTask)
	t.Setenv("FAKE_COMMANDS", `"help","code-review:code-review"`)
	if _, err := Run(t.Context(), f.opts); err == nil || !strings.Contains(err.Error(), "/plugin install seniorkit") {
		t.Fatalf("run without the plugin: %v", err)
	}
	if _, err := Preview(t.Context(), f.opts); err == nil || !strings.Contains(err.Error(), "/seniorkit:build") {
		t.Fatalf("preview without the plugin: %v", err)
	}
	if calls, _ := os.ReadFile(filepath.Join(f.state, "calls")); len(calls) > 0 {
		t.Fatalf("a task was started:\n%s", calls)
	}
	t.Setenv("FAKE_COMMANDS", `"help","seniorkit:build","seniorkit:run"`)
	if s := statuses(f.run(t)); s["T-1"] != StatusMerged {
		t.Fatalf("with the plugin: %v\n%s", s, f.progress.String())
	}
}

// When the secret scan cannot run, the task is not merged: unattended work
// is never put on the user's branch unchecked.
func TestUnscannedTaskIsNotMerged(t *testing.T) {
	f := newFixture(t, oneTask)
	// An allowlist that cannot be read makes the scan fail.
	if err := os.MkdirAll(filepath.Join(f.dir, ".seniorkit", "secrets-allow.yaml", "x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.dir, ".seniorkit", "secrets-allow.yaml", "x", "keep"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	f.git(t, "add", "-A")
	f.git(t, "commit", "-qm", "broken allowlist")
	rep := f.run(t)
	if s := statuses(rep); s["T-1"] != StatusChecks || !strings.Contains(rep.Tasks[0].Message, "secret scan could not run") {
		t.Fatalf("statuses %v: %s\n%s", s, rep.Tasks[0].Message, f.progress.String())
	}
	if got := f.git(t, "log", "--format=%s"); strings.Contains(got, "T-1") {
		t.Errorf("an unscanned task landed:\n%s", got)
	}
}
