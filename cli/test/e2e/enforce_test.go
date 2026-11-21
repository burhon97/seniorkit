package e2e

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

var updateGolden = flag.Bool("update", false, "rewrite golden files")

// runWith is run with extra environment and stdin.
func runWith(t *testing.T, dir string, env []string, stdin string, args ...string) result {
	t.Helper()
	cmd := exec.Command(bin, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	cmd.Stdin = strings.NewReader(stdin)
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err := cmd.Run()
	code := 0
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		code = ee.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	return result{code, out.String(), errOut.String()}
}

func write(t *testing.T, dir, name, content string) {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func mustInit(t *testing.T, dir string, args ...string) {
	t.Helper()
	if r := run(t, dir, append([]string{"init", "--yes"}, args...)...); r.code != 0 {
		t.Fatalf("init: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
}

// switchToPrisma swaps drizzle for prisma in the react-vite-node fixture.
func switchToPrisma(t *testing.T, dir string) {
	t.Helper()
	pkg := read(t, dir, "package.json")
	pkg = strings.Replace(pkg, `"drizzle-orm"`, `"@prisma/client"`, 1)
	write(t, dir, "package.json", pkg)
	write(t, dir, "prisma/schema.prisma", "datasource db {\n  provider = \"postgresql\"\n  url      = env(\"DATABASE_URL\")\n}\n")
}

// The demo scenario of S2: adding Prisma changes only the Prisma-related
// rules, and the summary says so.
func TestUpdateAfterAddingPrisma(t *testing.T) {
	dir := copyFixture(t, "react-vite-node-clean")
	if !strings.Contains(read(t, dir, "package.json"), `"drizzle-orm"`) {
		t.Fatal("fixture changed: expected drizzle-orm in package.json")
	}
	mustInit(t, dir)
	switchToPrisma(t, dir)

	r := run(t, dir, "update", "--dry-run")
	if r.code != 0 {
		t.Fatalf("exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	goldenPath := filepath.Join(golden, "update", "react-vite-node-prisma.txt")
	if *updateGolden {
		write(t, filepath.Dir(goldenPath), filepath.Base(goldenPath), r.stdout)
	}
	want, err := os.ReadFile(goldenPath)
	if err != nil {
		t.Fatalf("%v (run with -update to create)", err)
	}
	if r.stdout != string(want) {
		t.Fatalf("update output differs from %s (run with -update after reviewing):\n%s", goldenPath, r.stdout)
	}

	if r := run(t, dir, "update", "--yes"); r.code != 0 {
		t.Fatalf("apply: exit %d\n%s", r.code, r.stderr)
	}
	r = run(t, dir, "update")
	if r.code != 0 || !strings.Contains(r.stdout, "Stack unchanged") || !strings.Contains(r.stdout, "Up to date.") {
		t.Fatalf("second update: exit %d\n%s", r.code, r.stdout)
	}
}

func TestUpdateNeedsInit(t *testing.T) {
	dir := copyFixture(t, "go-api-clean")
	r := run(t, dir, "update")
	if r.code != 1 || !strings.Contains(r.stderr, "run `seniorkit init` first") {
		t.Fatalf("exit %d\n%s", r.code, r.stderr)
	}
}

// A built-in agent the user edits or replaces (for example with one from the
// web) becomes theirs: update keeps it, stops tracking it, and stays quiet
// about it. Skills an earlier version generated are released the same way.
func TestReplacedAgentBecomesTheUsers(t *testing.T) {
	dir := copyFixture(t, "go-api-clean")
	mustInit(t, dir)
	agent := ".claude/agents/backend-reviewer.md"
	if !strings.Contains(read(t, dir, agent), "name: backend-reviewer") {
		t.Fatal("no built-in agent after init")
	}
	web := "---\nname: backend-reviewer\ndescription: from the web\n---\nweb body\n"
	write(t, dir, agent, web)
	skill := ".claude/skills/go-testing/SKILL.md"
	write(t, dir, skill, "---\nname: go-testing\n---\nold\n")
	st := read(t, dir, ".seniorkit/state.json")
	write(t, dir, ".seniorkit/state.json", strings.Replace(st, `"files": {`, `"files": {
    "`+skill+`": { "hash": "0000" },`, 1))

	for range 2 {
		r := run(t, dir, "update", "--yes")
		if r.code != 0 || !strings.Contains(r.stdout, agent+": yours, left alone") || strings.Contains(r.stdout, "kept your edits") {
			t.Fatalf("exit %d\n%s%s", r.code, r.stdout, r.stderr)
		}
	}
	if read(t, dir, agent) != web || !exists(dir, skill) {
		t.Fatal("the user's files were changed")
	}
	state := read(t, dir, ".seniorkit/state.json")
	if strings.Contains(state, agent) || strings.Contains(state, skill) {
		t.Fatalf("state still tracks them:\n%s", state)
	}
	r := run(t, dir, "update", "--json", "--dry-run")
	if !strings.Contains(r.stdout, `"name": "backend-reviewer",`) || !strings.Contains(r.stdout, `"agent": "own"`) || !strings.Contains(r.stdout, `"agent": "builtin"`) {
		t.Fatalf("team ownership not reported:\n%s", r.stdout)
	}

	// A built-in agent the user deletes stays deleted.
	dev := ".claude/agents/backend-dev.md"
	if err := os.Remove(filepath.Join(dir, dev)); err != nil {
		t.Fatal(err)
	}
	if r := run(t, dir, "update", "--yes"); r.code != 0 || exists(dir, dev) {
		t.Fatalf("deleted agent came back: exit %d\n%s", r.code, r.stdout)
	}
}

func TestUserSettingsArePreserved(t *testing.T) {
	dir := copyFixture(t, "go-api-clean")
	user := `{
  "permissions": { "allow": ["Bash(make test)"] },
  "hooks": {
    "PostToolUse": [{ "matcher": "Write", "hooks": [{ "type": "command", "command": "gofmt -w ." }] }]
  }
}
`
	write(t, dir, ".claude/settings.json", user)
	mustInit(t, dir)
	got := read(t, dir, ".claude/settings.json")
	for _, want := range []string{`"Bash(make test)"`, `"gofmt -w ."`, `"seniorkit hook secret-scan"`} {
		if !strings.Contains(got, want) {
			t.Errorf("settings missing %s:\n%s", want, got)
		}
	}
	if strings.Index(got, "permissions") > strings.Index(got, "hooks") {
		t.Error("key order changed")
	}
}

func TestInvalidSettingsAbortsWithoutWriting(t *testing.T) {
	dir := copyFixture(t, "go-api-clean")
	write(t, dir, ".claude/settings.json", "{ \"hooks\": { ,} }\n")
	r := run(t, dir, "init", "--yes")
	if r.code != 1 || !strings.Contains(r.stderr, "not valid JSON") || !strings.Contains(r.stderr, "nothing was written") {
		t.Fatalf("exit %d\n%s", r.code, r.stderr)
	}
	if exists(dir, "CLAUDE.md") || read(t, dir, ".claude/settings.json") != "{ \"hooks\": { ,} }\n" {
		t.Fatal("files were written")
	}
}

func gitInit(t *testing.T, dir string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	cmd := exec.Command("git", "-C", dir, "init", "-q")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
}

func gitEnv() []string {
	return []string{
		"PATH=" + filepath.Dir(bin) + string(os.PathListSeparator) + os.Getenv("PATH"),
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com",
	}
}

func git(t *testing.T, dir string, args ...string) (string, error) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), gitEnv()...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// With --git-hooks, a plain `git commit` (Codex, a terminal) is checked too.
func TestGitHookBlocksSecretCommit(t *testing.T) {
	dir := copyFixture(t, "go-api-clean")
	gitInit(t, dir)
	mustInit(t, dir, "--git-hooks")
	info, err := os.Stat(filepath.Join(dir, ".git/hooks/pre-commit"))
	if err != nil || (info.Mode().Perm()&0o100 == 0 && runtime.GOOS != "windows") { // Git for Windows runs hooks without modes
		t.Fatalf("hook not installed as executable: %v", err)
	}

	write(t, dir, "internal/config/aws.go", "package config\n\nconst accessKey = \""+"AKIA"+"Q3ZJ7W2KXN4RT5PL"+"\"\n")
	if out, err := git(t, dir, "add", "."); err != nil {
		t.Fatal(out)
	}
	out, err := git(t, dir, "commit", "-m", "add config")
	if err == nil || !strings.Contains(out, "internal/config/aws.go:3") {
		t.Fatalf("commit with a secret was not blocked (err=%v):\n%s", err, out)
	}
	if strings.Contains(out, "Q3ZJ7W2KXN4RT5PL") {
		t.Fatal("hook output leaks the secret")
	}
}

func TestGitHookRefusesForeignHook(t *testing.T) {
	dir := copyFixture(t, "go-api-clean")
	gitInit(t, dir)
	foreign := "#!/bin/sh\nnpx lint-staged\n"
	write(t, dir, ".git/hooks/pre-commit", foreign)
	r := run(t, dir, "init", "--yes", "--git-hooks")
	if r.code != 0 || !strings.Contains(r.stdout, "pre-commit: skipped (a pre-commit hook that SeniorKit did not write exists") {
		t.Fatalf("exit %d\n%s", r.code, r.stdout)
	}
	if read(t, dir, ".git/hooks/pre-commit") != foreign {
		t.Fatal("foreign hook overwritten")
	}

	dir = copyFixture(t, "go-api-clean")
	gitInit(t, dir)
	if out, err := git(t, dir, "config", "core.hooksPath", ".husky"); err != nil {
		t.Fatal(out)
	}
	r = run(t, dir, "init", "--yes", "--git-hooks")
	if r.code != 0 || !strings.Contains(r.stdout, `core.hooksPath is ".husky"`) || exists(dir, ".git/hooks/pre-commit") {
		t.Fatalf("exit %d\n%s", r.code, r.stdout)
	}
}

// The Claude Code side: the hook command reads the tool call on stdin and
// exits 2 to block it.
func TestHookCommandBlocksWrite(t *testing.T) {
	dir := t.TempDir()
	in := map[string]any{
		"cwd": dir, "hook_event_name": "PreToolUse", "tool_name": "Write",
		"tool_input": map[string]any{"file_path": filepath.Join(dir, "pay.ts"), "content": "stripe('" + "sk_" + "live_" + "51Hq8Rk2Lm9Wt4Zp8Nb3VcYx7Q" + "')\n"},
	}
	payload, _ := json.Marshal(in)
	r := runWith(t, dir, nil, string(payload), "hook", "secret-scan")
	if r.code != 2 || !strings.Contains(r.stderr, "pay.ts:1: Stripe live secret key") {
		t.Fatalf("exit %d\n%s", r.code, r.stderr)
	}
	r = runWith(t, dir, nil, "{not json", "hook", "secret-scan")
	if r.code != 0 || !strings.Contains(r.stderr, "warning") {
		t.Fatalf("malformed input must warn and allow: exit %d\n%s", r.code, r.stderr)
	}
}

func TestDoctor(t *testing.T) {
	data, err := os.ReadFile("../../../schemas/doctor-output.v1.json")
	if err != nil {
		t.Fatal(err)
	}
	doc, _ := jsonschema.UnmarshalJSON(bytes.NewReader(data))
	c := jsonschema.NewCompiler()
	if err := c.AddResource("doctor.json", doc); err != nil {
		t.Fatal(err)
	}
	sch, err := c.Compile("doctor.json")
	if err != nil {
		t.Fatal(err)
	}

	dir := copyFixture(t, "go-api-clean")
	env := gitEnv()
	r := runWith(t, dir, env, "", "doctor")
	if r.code != 1 || !strings.Contains(r.stdout, "seniorkit init") {
		t.Fatalf("before init: exit %d\n%s", r.code, r.stdout)
	}
	mustInit(t, dir)
	r = runWith(t, dir, env, "", "doctor", "--json")
	if r.code != 0 {
		t.Fatalf("after init: exit %d\n%s", r.code, r.stdout)
	}
	inst, err := jsonschema.UnmarshalJSON(strings.NewReader(r.stdout))
	if err != nil {
		t.Fatal(err)
	}
	if err := sch.Validate(inst); err != nil {
		t.Fatalf("doctor output violates schema: %v\n%s", err, r.stdout)
	}

	// Without seniorkit on PATH the hooks cannot run: unhealthy.
	r = runWith(t, dir, []string{"PATH=/usr/bin:/bin"}, "", "doctor")
	if r.code != 1 || !strings.Contains(r.stdout, "not on PATH") {
		t.Fatalf("missing binary: exit %d\n%s", r.code, r.stdout)
	}
}

func TestAuditEndToEnd(t *testing.T) {
	data, err := os.ReadFile("../../../schemas/audit-report.v1.json")
	if err != nil {
		t.Fatal(err)
	}
	doc, _ := jsonschema.UnmarshalJSON(bytes.NewReader(data))
	c := jsonschema.NewCompiler()
	if err := c.AddResource("audit.json", doc); err != nil {
		t.Fatal(err)
	}
	sch, err := c.Compile("audit.json")
	if err != nil {
		t.Fatal(err)
	}

	dir := copyFixture(t, "go-api-vuln")
	r := run(t, dir, "audit", "--format", "json", "--fail-under", "80")
	if r.code != 4 {
		t.Fatalf("exit %d, want 4\n%s", r.code, r.stderr)
	}
	inst, err := jsonschema.UnmarshalJSON(strings.NewReader(r.stdout))
	if err != nil {
		t.Fatal(err)
	}
	if err := sch.Validate(inst); err != nil {
		t.Fatalf("report violates schema: %v", err)
	}
	var before struct {
		Score struct{ Overall int } `json:"score"`
	}
	_ = json.Unmarshal([]byte(r.stdout), &before)
	for _, leak := range []string{"Wq7Lm2Xk9Rt4", "k8Jw2Lq9", "SELECT id, name"} {
		if strings.Contains(r.stdout, leak) {
			t.Fatalf("report contains source or secret text %q", leak)
		}
	}

	// Fix two issues the way /seniorkit:audit would, then suppress one with a reason.
	admin := strings.Replace(read(t, dir, "internal/admin/admin.go"), "InsecureSkipVerify: true", "MinVersion: tls.VersionTLS12", 1)
	write(t, dir, "internal/admin/admin.go", admin)
	mustInit(t, dir)
	write(t, dir, ".seniorkit/audit-ignore.yaml", "ignore:\n  - check: go.shell-exec\n    path: internal/admin/**\n    reason: admin-only maintenance tool, input comes from an allowlist\n")

	r = run(t, dir, "audit", "--format", "json")
	var after struct {
		Score      struct{ Overall int } `json:"score"`
		Suppressed []struct {
			CheckID string `json:"checkId"`
		} `json:"suppressed"`
	}
	if r.code != 0 || json.Unmarshal([]byte(r.stdout), &after) != nil {
		t.Fatalf("exit %d\n%s", r.code, r.stderr)
	}
	if after.Score.Overall <= before.Score.Overall || len(after.Suppressed) != 1 {
		t.Fatalf("score %d -> %d, suppressed %v", before.Score.Overall, after.Score.Overall, after.Suppressed)
	}
	if strings.Contains(r.stdout, `"checkId": "go.insecure-skip-verify"`) {
		t.Fatal("fixed finding still reported")
	}
}
