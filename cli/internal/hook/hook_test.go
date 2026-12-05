package hook

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/burhon97/seniorkit/cli/internal/model"
)

// Secrets are assembled at runtime so no flaggable literal is committed.
var (
	awsKey    = "AKIA" + "Q3ZJ7W2KXN4RT5PL"
	stripeKey = "sk_" + "live_" + "51Hq8Rk2Lm9Wt4Zp8Nb3VcYx7Q"
	slackTok  = "xoxb-" + "2847561039-4829173650-Rk2Lm9Wt4Zp8"
)

func payload(t *testing.T, name, root, secret string) *Input {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "payloads", name))
	if err != nil {
		t.Fatal(err)
	}
	s := strings.NewReplacer("{{ROOT}}", filepath.ToSlash(root), "{{SECRET}}", secret).Replace(string(data))
	in, err := ParseInput(strings.NewReader(s))
	if err != nil {
		t.Fatal(err)
	}
	return in
}

func TestSecretScanPayloads(t *testing.T) {
	t.Setenv("CLAUDE_PROJECT_DIR", "")
	root := t.TempDir()
	for _, tc := range []struct {
		file, secret, where string
	}{
		{"write.json", awsKey, "src/config.ts:3"},
		{"edit.json", stripeKey, "src/pay.ts: "},
		{"multiedit.json", slackTok, "internal/notify/slack.go: "},
	} {
		t.Run(tc.file, func(t *testing.T) {
			res := SecretScan(context.Background(), payload(t, tc.file, root, tc.secret))
			if !res.Blocked || !strings.Contains(res.Reason, tc.where) {
				t.Fatalf("want a block naming %q, got %+v", tc.where, res)
			}
			if strings.Contains(res.Reason, tc.secret) {
				t.Fatal("block message leaks the secret")
			}
			clean := SecretScan(context.Background(), payload(t, tc.file, root, "process.env.KEY"))
			if clean.Blocked {
				t.Fatalf("clean content blocked: %s", clean.Reason)
			}
		})
	}
}

func TestSecretScanSkipsLocalEnvFiles(t *testing.T) {
	in := &Input{Cwd: "/p", ToolName: "Write", ToolInput: ToolInput{FilePath: "/p/.env.local", Content: "AWS_KEY=" + awsKey}}
	if res := SecretScan(context.Background(), in); res.Blocked {
		t.Fatalf("writing a secret to .env.local is the right place: %s", res.Reason)
	}
}

func TestSecretScanCommit(t *testing.T) {
	root := gitRepo(t)
	t.Setenv("CLAUDE_PROJECT_DIR", root)
	writeFile(t, root, "src/config.ts", "export const id = '"+awsKey+"'\n")

	// The command stages the file itself, so the hook must look past the index.
	res := SecretScan(context.Background(), payload(t, "bash-commit.json", root, ""))
	if !res.Blocked || !strings.Contains(res.Reason, "src/config.ts:1") {
		t.Fatalf("want block on the untracked file, got %+v", res)
	}

	// Staged then committed plainly.
	runGit(t, root, "add", ".")
	in := &Input{ToolName: "Bash", ToolInput: ToolInput{Command: "git commit -m wip"}}
	if res := SecretScan(context.Background(), in); !res.Blocked || !strings.Contains(res.Reason, "src/config.ts:1") {
		t.Fatalf("want block on the staged line, got %+v", res)
	}

	// Fix it: only added lines count, so the removed secret is fine.
	writeFile(t, root, "src/config.ts", "export const id = process.env.AWS_ACCESS_KEY_ID\n")
	runGit(t, root, "add", ".")
	if res := SecretScan(context.Background(), in); res.Blocked {
		t.Fatalf("clean commit blocked: %s", res.Reason)
	}

	// Non-commit commands are ignored.
	if res := SecretScan(context.Background(), payload(t, "bash-other.json", root, "")); res.Blocked || len(res.Warnings) > 0 {
		t.Fatalf("ls should pass silently, got %+v", res)
	}
}

func TestSecretScanBlocksStagedEnvFile(t *testing.T) {
	root := gitRepo(t)
	t.Setenv("CLAUDE_PROJECT_DIR", root)
	writeFile(t, root, ".env", "DATABASE_URL=postgres://localhost/app\n")
	runGit(t, root, "add", "-f", ".env")
	res := SecretScan(context.Background(), &Input{ToolName: "Bash", ToolInput: ToolInput{Command: "git commit -m env"}})
	if !res.Blocked || !strings.Contains(res.Reason, "local env file(s) .env") {
		t.Fatalf("want block on staged .env, got %+v", res)
	}
}

func TestScanStaged(t *testing.T) {
	root := gitRepo(t)
	writeFile(t, root, "a.go", "package a\n\nvar k = \""+awsKey+"\"\n")
	runGit(t, root, "add", ".")
	if res := ScanStaged(context.Background(), root); !res.Blocked || !strings.Contains(res.Reason, "a.go:3") {
		t.Fatalf("got %+v", res)
	}
}

func TestSecretScanOutsideGitWarnsAndAllows(t *testing.T) {
	root := t.TempDir()
	t.Setenv("CLAUDE_PROJECT_DIR", root)
	res := SecretScan(context.Background(), &Input{ToolName: "Bash", ToolInput: ToolInput{Command: "git commit -m x"}})
	if res.Blocked || len(res.Warnings) == 0 {
		t.Fatalf("want a warning and no block, got %+v", res)
	}
}

func TestParseInputErrors(t *testing.T) {
	for _, in := range []string{"", "not json", `{"tool_input": {}}`} {
		if _, err := ParseInput(strings.NewReader(in)); err == nil {
			t.Errorf("ParseInput(%q) succeeded", in)
		}
	}
}

func TestParseCommit(t *testing.T) {
	for cmd, want := range map[string]*Commit{
		`git commit -m "x"`:                      {},
		`git commit -am "x"`:                     {All: true},
		`git commit --all -m x`:                  {All: true},
		`git add . && git commit -m x`:           {AddAll: true},
		`git add -A; git commit -m x`:            {AddAll: true},
		`git add src/a.ts lib && git commit`:     {AddPaths: []string{"src/a.ts", "lib"}},
		`git add "b c.ts" && git commit`:         {AddAll: true},
		`cd web; git -C .. commit -m x`:          {},
		`GIT_AUTHOR_NAME=a git -c x=y commit`:    {},
		`/usr/bin/git commit --amend --no-edit`:  {},
		`git status && git log --oneline -3`:     nil,
		`echo "git commit"`:                      nil,
		`git commit-tree abc`:                    nil,
		`go test ./... && git commit -m "done"`:  {},
		"git add -A\ngit commit -m 'multi line'": {AddAll: true},
		// Forms that used to slip past the tokenizer.
		`sh -c 'git commit -m x'`:                             {},
		`bash -lc "git add . && git commit -m x"`:             {AddAll: true},
		`eval "git commit -am x"`:                             {All: true},
		`{ git commit -m x; }`:                                {},
		`if true; then git commit -m x; fi`:                   {},
		`sudo git commit -m x`:                                {},
		`sudo -u bob git commit -m x`:                         {},
		`time git commit -m x`:                                {},
		`"git" commit -m x`:                                   {},
		`'git' "commit" -m x`:                                 {},
		"echo `git commit -m x`":                              {},
		`git commit -m "a; b && c | d"`:                       {},
		`git commit -m "add a -a flag" --no-verify`:           {},
		`git commit -m x src/a.ts`:                            {AddPaths: []string{"src/a.ts"}},
		`git commit -m x -- src/a.ts lib`:                     {AddPaths: []string{"src/a.ts", "lib"}},
		`git commit --message x -F msg.txt --author a`:        {},
		`git commit -m x "b c.ts"`:                            {AddAll: true},
		`git commit --pathspec-from-file list.txt`:            {AddAll: true},
		`git add src/*.ts && git commit`:                      {AddAll: true},
		`echo "$(git commit -m x)"`:                           {},
		`echo "$(git add . && git commit -m x)"`:              {AddAll: true},
		"echo \"`git commit -am x`\"":                         {All: true},
		`x="$(true; git commit -m x)"`:                        {},
		"git commit -m \"$(cat <<EOF\nfix: a thing\nEOF\n)\"": {},
		`git -c alias.x=commit x -m m`:                        {},
		`git -c alias.ci='commit -a' ci -m m`:                 {All: true},
		`git -c alias.c='!git commit' c -m m`:                 {},
		`git -c alias.a=add a . && git commit -m m`:           {AddAll: true},
		`git -c alias.l=log l --oneline`:                      nil,
		`git -c alias.c='!git commit -a' c`:                   {All: true},
		`git -c alias.c='!f() { git commit; }; f' c`:          {},
		`git -c alias.X=commit x -m m`:                        {},
		`git -c alias.ci=commit CI -m m`:                      {},
		`git -c alias.a=ci -c alias.ci='commit -a' a -m m`:    {All: true},
		`git -c alias.s='-C sub commit' s -m m`:               {},
		`git --config-env=alias.x=CMD x -m m`:                 {},
		`git --config-env alias.x=CMD x`:                      {},
		`git -c alias.x=x x`:                                  {},
		`git -c alias.x=log --config-env=alias.y=V x`:         nil,
		`echo 'sh -c "git commit"'`:                           nil,
		`git log --grep commit`:                               nil,
	} {
		got, ok := ParseCommit(cmd)
		if (want != nil) != ok || (ok && !reflect.DeepEqual(got, *want)) {
			t.Errorf("ParseCommit(%q) = %+v, %v; want %+v", cmd, got, ok, want)
		}
	}
}

// `git add one-file && git commit` scans that file only, not every
// untracked file in the tree.
func TestSecretScanCommitScopesToAddedPaths(t *testing.T) {
	root := gitRepo(t)
	t.Setenv("CLAUDE_PROJECT_DIR", root)
	writeFile(t, root, "notes/log.txt", "token "+awsKey+"\n") // untracked, not being added
	writeFile(t, root, "src/a.ts", "export const a = 1\n")
	in := &Input{ToolName: "Bash", ToolInput: ToolInput{Command: "git add src/a.ts && git commit -m a"}}
	if res := SecretScan(context.Background(), in); res.Blocked {
		t.Fatalf("scanned a file outside the git add paths: %s", res.Reason)
	}
	writeFile(t, root, "src/b.ts", "export const k = '"+awsKey+"'\n")
	in.ToolInput.Command = "git add src && git commit -m b"
	if res := SecretScan(context.Background(), in); !res.Blocked || !strings.Contains(res.Reason, "src/b.ts:1") || strings.Contains(res.Reason, "notes/") {
		t.Fatalf("want block on src/b.ts only, got %+v", res)
	}
	in.ToolInput.Command = "git add -A && git commit -m all"
	if res := SecretScan(context.Background(), in); !strings.Contains(res.Reason, "notes/log.txt:1") {
		t.Fatalf("git add -A includes every file, got %+v", res)
	}
}

// An added line that looks like a diff header must not hide the lines after
// it: "++ x" in a file is "+++ x" in the diff.
func TestParseDiffHeaderLookalikes(t *testing.T) {
	diff := "diff --git a/x.md b/x.md\n--- a/x.md\n+++ b/x.md\n@@ -0,0 +1,5 @@\n+one\n+++ b/other.md\n+@@ -1 +9 @@\n+-- old\n+five\n" +
		"@@ -7,2 +12 @@\n-++ gone\n--- gone\n+twelve\n\\ No newline at end of file\n"
	got := addedLines{}
	parseDiff([]byte(diff), got)
	want := map[int]string{1: "one", 2: "++ b/other.md", 3: "@@ -1 +9 @@", 4: "-- old", 5: "five", 12: "twelve"}
	if !reflect.DeepEqual(map[string]map[int]string(got), map[string]map[int]string{"x.md": want}) {
		t.Fatalf("got %v, want x.md: %v", got, want)
	}
}

// The commit hook finds a secret on a line that follows a "++ " line.
func TestSecretScanSeesPastHeaderLookalike(t *testing.T) {
	root := gitRepo(t)
	t.Setenv("CLAUDE_PROJECT_DIR", root)
	writeFile(t, root, "notes.md", "++ b/decoy\nkey = '"+awsKey+"'\n")
	in := &Input{ToolName: "Bash", ToolInput: ToolInput{Command: "git add -A && git commit -m x"}}
	if res := SecretScan(context.Background(), in); !res.Blocked || !strings.Contains(res.Reason, "notes.md:2") {
		t.Fatalf("want block on notes.md:2, got %+v", res)
	}
	runGit(t, root, "add", "-A")
	in.ToolInput.Command = "git commit -m x"
	if res := SecretScan(context.Background(), in); !res.Blocked || !strings.Contains(res.Reason, "notes.md:2") {
		t.Fatalf("staged: want block on notes.md:2, got %+v", res)
	}
}

// `git commit <path>` commits the working-tree content of that path.
func TestSecretScanCommitPathspec(t *testing.T) {
	root := gitRepo(t)
	t.Setenv("CLAUDE_PROJECT_DIR", root)
	writeFile(t, root, "a.ts", "export const a = 1\n")
	runGit(t, root, "add", "-A")
	runGit(t, root, "commit", "-q", "-m", "init")
	writeFile(t, root, "a.ts", "export const a = '"+awsKey+"'\n") // unstaged
	in := &Input{ToolName: "Bash", ToolInput: ToolInput{Command: "git commit -m x"}}
	if res := SecretScan(context.Background(), in); res.Blocked {
		t.Fatalf("a plain commit does not include unstaged changes: %s", res.Reason)
	}
	in.ToolInput.Command = "git commit -m x a.ts"
	if res := SecretScan(context.Background(), in); !res.Blocked || !strings.Contains(res.Reason, "a.ts:1") {
		t.Fatalf("want block on a.ts:1, got %+v", res)
	}
}

func TestParseDiff(t *testing.T) {
	diff := "diff --git a/x.go b/x.go\n--- a/x.go\n+++ b/x.go\n@@ -3,0 +4,2 @@ func f() {\n+one\n+two\n@@ -10 +12 @@\n-old\n+new\n" +
		"diff --git a/gone.go b/gone.go\n--- a/gone.go\n+++ /dev/null\n@@ -1 +0,0 @@\n-bye\n"
	got := addedLines{}
	parseDiff([]byte(diff), got)
	want := map[int]string{4: "one", 5: "two", 12: "new"}
	if len(got) != 1 || len(got["x.go"]) != 3 {
		t.Fatalf("got %v", got)
	}
	for n, s := range want {
		if got["x.go"][n] != s {
			t.Errorf("line %d = %q, want %q", n, got["x.go"][n], s)
		}
	}
}

func commitInput(root string) *Input {
	return &Input{Cwd: root, ToolName: "Bash", ToolInput: ToolInput{Command: "git commit -m x"}}
}

func TestPreCommit(t *testing.T) {
	root := t.TempDir()
	t.Setenv("CLAUDE_PROJECT_DIR", "")
	ok := model.Command{Name: "lint", Argv: []string{"sh", "-c", "echo lint ok"}}
	fail := model.Command{Name: "test", Argv: []string{"sh", "-c", "echo 'FAIL TestLogin: want 200, got 500'; exit 1"}}
	missing := model.Command{Name: "lint", Argv: []string{"seniorkit-no-such-tool", "run"}}
	// `npm test` runs but vitest is not installed: an environment problem, not a failing test.
	uninstalled := model.Command{Name: "test", Argv: []string{"sh", "-c", "echo 'sh: vitest: command not found'; exit 127"}}

	res := PreCommit(context.Background(), commitInput(root), Options{Checks: &Checks{Verify: []model.Command{ok, missing, uninstalled}}})
	if res.Blocked || len(res.Warnings) != 2 || !strings.Contains(res.Warnings[0], "not installed") || !strings.Contains(res.Warnings[1], "vitest") {
		t.Fatalf("passing checks with a missing tool: %+v", res)
	}

	res = PreCommit(context.Background(), commitInput(root), Options{Checks: &Checks{Verify: []model.Command{ok, fail}}})
	if !res.Blocked || !strings.Contains(res.Reason, "FAIL TestLogin") || !strings.Contains(res.Reason, "exit 1") {
		t.Fatalf("failing test must block with its output: %+v", res)
	}

	other := &Input{Cwd: root, ToolName: "Bash", ToolInput: ToolInput{Command: "go build ./..."}}
	if res := PreCommit(context.Background(), other, Options{Checks: &Checks{Verify: []model.Command{fail}}}); res.Blocked {
		t.Fatal("non-commit commands must not run checks")
	}
}

func TestPreCommitTimeout(t *testing.T) {
	root := t.TempDir()
	t.Setenv("CLAUDE_PROJECT_DIR", "")
	// The child sleeps; killing only sh would leave it holding the pipe.
	slow := model.Command{Name: "test", Argv: []string{"sh", "-c", "sleep 30 & sleep 30; wait"}}
	start := time.Now()
	res := PreCommit(context.Background(), commitInput(root), Options{Timeout: 300 * time.Millisecond, Checks: &Checks{Verify: []model.Command{slow}}})
	if d := time.Since(start); d > 5*time.Second {
		t.Fatalf("timeout not honored: took %s", d)
	}
	if !res.Blocked || !strings.Contains(res.Reason, "timed out") {
		t.Fatalf("want a timeout block, got %+v", res)
	}
}

func TestPreCommitWithoutState(t *testing.T) {
	root := t.TempDir()
	t.Setenv("CLAUDE_PROJECT_DIR", "")
	res := PreCommit(context.Background(), commitInput(root), Options{})
	if res.Blocked || len(res.Warnings) != 1 || !strings.Contains(res.Warnings[0], "seniorkit init") {
		t.Fatalf("got %+v", res)
	}
}

func TestResolveFromState(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, ".seniorkit/state.json", `{"schemaVersion": 1, "packs": [{"id": "typescript", "version": "0.1.0"}],
  "facets": {"language": ["typescript"], "package_manager": ["pnpm"], "script": ["lint", "test"]}, "files": {}}`)
	c, err := Resolve(root)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, v := range c.Verify {
		got = append(got, v.String())
	}
	if want := "pnpm lint|npx --no-install tsc --noEmit|pnpm test"; strings.Join(got, "|") != want {
		t.Fatalf("verify = %q, want %q", strings.Join(got, "|"), want)
	}
	if len(c.Audits) != 1 || c.Audits[0].Argv[0] != "pnpm" {
		t.Fatalf("audits = %+v", c.Audits)
	}
}

func TestDepAudit(t *testing.T) {
	root := gitRepo(t)
	t.Setenv("CLAUDE_PROJECT_DIR", "")
	vulnerable := model.Audit{Format: "npm-audit", Files: []string{"package.json"},
		Argv: []string{"sh", "-c", `echo '{"metadata":{"vulnerabilities":{"low":3,"high":1,"critical":0}}}'; exit 1`}}
	clean := model.Audit{Format: "npm-audit", Files: []string{"package.json"},
		Argv: []string{"sh", "-c", `echo '{"metadata":{"vulnerabilities":{"low":3,"high":0,"critical":0}}}'`}}
	broken := model.Audit{Format: "npm-audit", Files: []string{"package.json"}, Argv: []string{"sh", "-c", "echo network error; exit 1"}}

	// No manifest in the commit: nothing runs.
	writeFile(t, root, "src/a.ts", "export {}\n")
	runGit(t, root, "add", ".")
	if res := DepAudit(context.Background(), commitInput(root), Options{Checks: &Checks{Audits: []model.Audit{vulnerable}}}); res.Blocked {
		t.Fatal("audit ran for a commit without manifest changes")
	}

	writeFile(t, root, "package.json", "{}\n")
	runGit(t, root, "add", ".")
	res := DepAudit(context.Background(), commitInput(root), Options{Checks: &Checks{Audits: []model.Audit{vulnerable}}})
	if !res.Blocked || !strings.Contains(res.Reason, "0 critical, 1 high") {
		t.Fatalf("want block, got %+v", res)
	}
	if res := DepAudit(context.Background(), commitInput(root), Options{Checks: &Checks{Audits: []model.Audit{clean}}}); res.Blocked {
		t.Fatalf("low severity must not block: %s", res.Reason)
	}
	if res := DepAudit(context.Background(), commitInput(root), Options{Checks: &Checks{Audits: []model.Audit{broken}}}); res.Blocked || len(res.Warnings) != 1 {
		t.Fatalf("a failing tool must warn, not block: %+v", res)
	}
}

func TestAuditFindingsGovulncheck(t *testing.T) {
	if v, ok := auditFindings("govulncheck", runResult{ExitCode: 3, Output: "Vulnerability #1: GO-2026-0001"}); !ok || !strings.Contains(v, "GO-2026") {
		t.Fatalf("exit 3 means vulnerabilities: %q %v", v, ok)
	}
	if _, ok := auditFindings("govulncheck", runResult{ExitCode: 1}); ok {
		t.Fatal("exit 1 is a tool failure")
	}
}

func TestGitPreCommit(t *testing.T) {
	root := gitRepo(t)
	writeFile(t, root, "a.go", "package a\n")
	runGit(t, root, "add", ".")
	fail := model.Command{Name: "test", Argv: []string{"sh", "-c", "echo boom; exit 2"}}
	if res := GitPreCommit(context.Background(), root, Options{Checks: &Checks{Verify: []model.Command{fail}}}); !res.Blocked || !strings.Contains(res.Reason, "boom") {
		t.Fatalf("got %+v", res)
	}
}

func gitRepo(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	root := t.TempDir()
	runGit(t, root, "init", "-q")
	return root
}

func runGit(t *testing.T, root string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func writeFile(t *testing.T, root, rel, content string) {
	t.Helper()
	p := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestResolveRunsEachWorkspaceInItsDirectory(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "web/package.json", "{}")
	writeFile(t, root, "api/go.mod", "module api\n")
	writeFile(t, root, ".seniorkit/state.json", `{"schemaVersion": 1,
  "packs": [{"id": "go", "version": "0.1.0"}, {"id": "typescript", "version": "0.1.0"}],
  "facets": {"language": ["go", "typescript"], "package_manager": ["pnpm"], "script": ["test"]},
  "workspaces": [
    {"dir": "api", "packs": ["go"], "facets": {"language": ["go"]}},
    {"dir": "web", "packs": ["typescript"], "facets": {"language": ["typescript"], "package_manager": ["pnpm"], "script": ["test"]}}
  ], "files": {}}`)
	c, err := Resolve(root)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, v := range c.Verify {
		got = append(got, v.String())
	}
	want := "cd api && go vet ./...|cd api && go test ./...|cd web && npx --no-install tsc --noEmit|cd web && pnpm test"
	if strings.Join(got, "|") != want {
		t.Fatalf("verify = %q\nwant %q", strings.Join(got, "|"), want)
	}
	var files []string
	for _, a := range c.Audits {
		files = append(files, a.Dir+":"+strings.Join(a.Files, ","))
	}
	if want := "api:api/go.mod,api/go.sum|web:web/package.json,web/pnpm-lock.yaml"; strings.Join(files, "|") != want {
		t.Fatalf("audits = %q, want %q", strings.Join(files, "|"), want)
	}
}

func TestResolveRejectsWorkspaceOutsideRoot(t *testing.T) {
	outside := t.TempDir()
	root := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{"../x", "/etc", "link", "missing"} {
		writeFile(t, root, ".seniorkit/state.json", `{"schemaVersion": 1, "packs": [{"id": "go", "version": "0.1.0"}],
  "facets": {}, "workspaces": [{"dir": "`+dir+`", "packs": ["go"], "facets": {}}], "files": {}}`)
		if _, err := Resolve(root); err == nil {
			t.Errorf("workspace %q: Resolve succeeded, want an error", dir)
		}
	}
}

func TestPreCommitRunsInWorkspaceDirectory(t *testing.T) {
	root := t.TempDir()
	t.Setenv("CLAUDE_PROJECT_DIR", "")
	writeFile(t, root, "pkg/marker", "")
	checks := &Checks{Verify: []model.Command{{Name: "here", Argv: []string{"test", "-f", "marker"}, Dir: "pkg"}}}
	if res := PreCommit(t.Context(), commitInput(root), Options{Checks: checks}); res.Blocked {
		t.Fatalf("blocked: %s", res.Reason)
	}
}

// Args globs append the matching project files to the command (there is no
// shell to expand them): .gitignore'd and other files are left out, and the
// step is skipped when nothing matches.
func TestPreCommitAppendsArgFiles(t *testing.T) {
	root := t.TempDir()
	t.Setenv("CLAUDE_PROJECT_DIR", "")
	writeFile(t, root, ".gitignore", "generated.sh\n")
	writeFile(t, root, "deploy.sh", "ok\n")
	writeFile(t, root, "scripts/build.sh", "ok\n")
	writeFile(t, root, "generated.sh", "bad\n")
	writeFile(t, root, "notes.txt", "bad\n")
	// Fails when any file it is given lacks "ok".
	lint := func(globs ...string) *Checks {
		return &Checks{Verify: []model.Command{{Name: "lint", Args: globs,
			Argv: []string{"sh", "-c", `for f; do grep -q ok "$f" || { echo "$f"; exit 1; }; done`, "sh"}}}}
	}
	if res := PreCommit(t.Context(), commitInput(root), Options{Checks: lint("**/*.sh")}); res.Blocked {
		t.Fatalf("clean scripts blocked: %s", res.Reason)
	}
	writeFile(t, root, "scripts/broken.sh", "bad\n")
	if res := PreCommit(t.Context(), commitInput(root), Options{Checks: lint("**/*.sh")}); !res.Blocked || !strings.Contains(res.Reason, "scripts/broken.sh") {
		t.Fatalf("bad script not reported: blocked=%v %s", res.Blocked, res.Reason)
	}
	if res := PreCommit(t.Context(), commitInput(root), Options{Checks: lint("**/*.ps1")}); res.Blocked {
		t.Fatalf("no matching files, but the step ran: %s", res.Reason)
	}
}

func TestAuditFindingsPipAudit(t *testing.T) {
	vuln := `Found 1 known vulnerability in 1 package
{"dependencies": [{"name": "flask", "version": "0.12", "vulns": [{"id": "PYSEC-2019-179", "fix_versions": ["1.0"]}]},
 {"name": "click", "version": "8.1.7", "vulns": []}], "fixes": []}`
	if v, ok := auditFindings("pip-audit", runResult{ExitCode: 1, Output: vuln}); !ok || !strings.Contains(v, "flask 0.12: PYSEC-2019-179 (fixed in 1.0)") {
		t.Fatalf("vulnerable: %q %v", v, ok)
	}
	if v, ok := auditFindings("pip-audit", runResult{Output: `{"dependencies": [{"name": "click", "version": "8.1.7", "vulns": []}]}`}); !ok || v != "" {
		t.Fatalf("clean: %q %v", v, ok)
	}
	if _, ok := auditFindings("pip-audit", runResult{ExitCode: 1, Output: "ERROR: no such file requirements.txt"}); ok {
		t.Fatal("an error without JSON is a tool failure")
	}
}

// A build wrapper without a JDK fails like a broken build; the hook treats it
// as a missing tool instead of blocking the commit.
func TestPreCommitSkipsWrapperWithoutJDK(t *testing.T) {
	root := t.TempDir()
	t.Setenv("CLAUDE_PROJECT_DIR", "")
	orig := missingNeed
	t.Cleanup(func() { missingNeed = orig })
	missingNeed = func(_ context.Context, name string) string {
		if name == "./mvnw" {
			return "java"
		}
		return ""
	}
	wrapper := model.Command{Name: "build", Argv: []string{"./mvnw", "-B", "-q", "verify"}}
	res := PreCommit(context.Background(), commitInput(root), Options{Checks: &Checks{Verify: []model.Command{wrapper}}})
	if res.Blocked || len(res.Warnings) != 1 || !strings.Contains(res.Warnings[0], "needs java") || !strings.Contains(res.Warnings[0], "seniorkit doctor --fix") {
		t.Fatalf("got %+v", res)
	}
}

// composer audit prints "advisories": [] when clean and an object keyed by
// package otherwise; low and medium advisories do not block.
func TestComposerAuditFindings(t *testing.T) {
	clean := `{"advisories": [], "abandoned": []}`
	if v, ok := auditFindings("composer-audit", runResult{Output: clean}); !ok || v != "" {
		t.Errorf("clean: %q, %v", v, ok)
	}
	vuln := `Some warning first
{"advisories": {"guzzlehttp/psr7": [{"advisoryId": "PKSA-1", "packageName": "guzzlehttp/psr7", "affectedVersions": "<1.9.1", "title": "Improper header validation", "cve": "CVE-2023-29197", "severity": "high"}],
 "monolog/monolog": [{"packageName": "monolog/monolog", "affectedVersions": "<1.0", "title": "Minor", "cve": "CVE-2000-1", "severity": "low"}],
 "acme/old": [{"packageName": "acme/old", "affectedVersions": "<2", "title": "Unrated issue", "cve": null, "severity": null}]}}`
	v, ok := auditFindings("composer-audit", runResult{ExitCode: 1, Output: vuln})
	if !ok || !strings.Contains(v, "guzzlehttp/psr7 <1.9.1: CVE-2023-29197") || !strings.Contains(v, "acme/old <2: Unrated issue") || strings.Contains(v, "monolog") {
		t.Errorf("vulnerable: %q, %v", v, ok)
	}
	if _, ok := auditFindings("composer-audit", runResult{ExitCode: 100, Output: "Could not open composer.lock"}); ok {
		t.Error("an error was read as a report")
	}
}

// `npx --no-install tool` without the tool in node_modules is a missing
// dependency, reported as a warning, not a failed check.
func TestPreCommitSkipsNpxToolNotInstalled(t *testing.T) {
	root := t.TempDir()
	t.Setenv("CLAUDE_PROJECT_DIR", "")
	writeFile(t, root, "a.css", "a{}\n")
	checks := &Checks{Verify: []model.Command{{Name: "stylelint", Args: []string{"**/*.css"},
		Argv: []string{"npx", "--no-install", "stylelint"}}}}
	res := PreCommit(t.Context(), commitInput(root), Options{Checks: checks})
	if res.Blocked || !strings.Contains(strings.Join(res.Warnings, "\n"), "stylelint is not installed in node_modules") {
		t.Fatalf("blocked=%v warnings=%v reason=%s", res.Blocked, res.Warnings, res.Reason)
	}
	if !nodeBinExists(root, "", "x") {
		writeFile(t, root, "node_modules/.bin/x", "")
		if !nodeBinExists(filepath.Join(root), "sub/dir", "x") {
			t.Fatal("hoisted node_modules/.bin not found from a subdirectory")
		}
	}
}

// An allowlist that cannot be used never turns the scanner off: the scan
// runs with no allowlist entries, which only blocks more, and says so.
func TestSecretScanWithInvalidAllowlist(t *testing.T) {
	t.Setenv("CLAUDE_PROJECT_DIR", "")
	for name, allow := range map[string]string{
		"bad yaml":  "allow: [\n",
		"no reason": "allow:\n  - path: src/config.ts\n",
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			if err := os.MkdirAll(filepath.Join(root, ".seniorkit"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(root, ".seniorkit", "secrets-allow.yaml"), []byte(allow), 0o644); err != nil {
				t.Fatal(err)
			}
			res := SecretScan(context.Background(), payload(t, "write.json", root, awsKey))
			if !res.Blocked {
				t.Fatalf("secret not blocked with an invalid allowlist: %+v", res)
			}
			if len(res.Warnings) == 0 || !strings.Contains(res.Warnings[0], "secrets-allow.yaml") {
				t.Fatalf("no warning about the allowlist: %+v", res.Warnings)
			}
			if clean := SecretScan(context.Background(), payload(t, "write.json", root, "process.env.KEY")); clean.Blocked {
				t.Fatalf("clean content blocked: %s", clean.Reason)
			}
		})
	}
}
