package run

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/burhon97/seniorkit/cli/internal/detect"
)

// sandboxRepo makes a repository with one commit on main and a task worktree
// on its own branch, the way a run sets one up.
func sandboxRepo(t *testing.T) (r repo, common, wt string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_AUTHOR_NAME", "T")
	t.Setenv("GIT_AUTHOR_EMAIL", "t@example.com")
	t.Setenv("GIT_COMMITTER_NAME", "T")
	t.Setenv("GIT_COMMITTER_EMAIL", "t@example.com")
	tmp := t.TempDir()
	root := filepath.Join(tmp, "app")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitT(t, root, "init", "-q", "-b", "main")
	gitT(t, root, "add", "-A")
	gitT(t, root, "commit", "-qm", "start")
	r = repo{Root: root, Branch: "main"}
	wt = filepath.Join(tmp, "worktrees", "T-1")
	if err := r.addWorktree(context.Background(), wt, "seniorkit/run/T-1"); err != nil {
		t.Fatal(err)
	}
	common, err := r.gitDir(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return r, common, wt
}

func gitT(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func samePath(a, b string) bool {
	ra, errA := filepath.EvalSymlinks(a)
	rb, errB := filepath.EvalSymlinks(b)
	return errA == nil && errB == nil && ra == rb
}

// Unattended Claude sessions run only the SeniorKit commands the build reads,
// and no curl, which a prefix rule cannot keep from sending files anywhere.
func TestAllowedToolsAreNarrow(t *testing.T) {
	got := allowedTools([]detect.Workspace{{Facets: detect.Facets{"language": {"typescript"}, "framework": {"react"}}}})
	for _, tool := range got {
		if strings.HasPrefix(tool, "Bash(curl") || strings.HasPrefix(tool, "Bash(wget") {
			t.Errorf("%s lets a session send data anywhere", tool)
		}
		if strings.HasPrefix(tool, "Bash(seniorkit") && !slices.Contains([]string{
			"Bash(seniorkit version:*)", "Bash(seniorkit config get:*)", "Bash(seniorkit context:*)", "Bash(seniorkit fetch --local:*)",
		}, tool) {
			t.Errorf("%s is broader than the build needs", tool)
		}
	}
	for _, want := range []string{"Bash(seniorkit version:*)", "Bash(seniorkit config get:*)", "Bash(seniorkit context:*)", "Bash(seniorkit fetch --local:*)"} {
		if !slices.Contains(got, want) {
			t.Errorf("missing %s", want)
		}
	}
}

// Codex may write the git folders a worktree commit needs, never the shared
// git folder itself, where config and hooks would run as the user.
func TestCodexWritableLeavesGitConfigAndHooks(t *testing.T) {
	r, common, _ := sandboxRepo(t)
	dirs, gotCommon := codexWritable(context.Background(), r, t.TempDir())
	if !samePath(gotCommon, common) {
		t.Fatalf("common = %q, want %q", gotCommon, common)
	}
	for _, d := range dirs {
		if samePath(d, common) || samePath(d, filepath.Join(common, "hooks")) || samePath(d, filepath.Join(common, "info")) {
			t.Errorf("%s is writable", d)
		}
	}
	for _, sub := range []string{"objects", "refs", "logs"} {
		if !slices.ContainsFunc(dirs, func(d string) bool { return samePath(d, filepath.Join(common, sub)) }) {
			t.Errorf("%s/%s is not writable: %v", common, sub, dirs)
		}
	}
}

// Each Codex session may also write its own worktree's metadata folder, and
// only once that folder is verified.
func TestCodexArgsAddOwnWorktreeMetadata(t *testing.T) {
	_, common, wt := sandboxRepo(t)
	c := Codex{GitCommon: common}
	own := filepath.Join(common, "worktrees", "T-1")
	added := func(args []string) bool {
		for i, a := range args {
			if a == "--add-dir" && i+1 < len(args) && samePath(args[i+1], own) {
				return true
			}
		}
		return false
	}
	if args := c.args(SessionSpec{Dir: wt, Prompt: "x"}); !added(args) {
		t.Fatalf("own worktree metadata not writable: %v", args)
	}
	if err := os.WriteFile(filepath.Join(wt, ".git"), []byte("gitdir: "+common+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, a := range c.args(SessionSpec{Dir: wt, Prompt: "x"}) {
		if samePath(a, common) || samePath(a, own) {
			t.Fatalf("a redirected worktree got %s writable", a)
		}
	}
}

// A session can rewrite its worktree's git pointers; the run refuses to run
// git there unless they still lead to the repository's own folders.
func TestWorktreeGitDirRefusesTampering(t *testing.T) {
	for name, tamper := range map[string]func(t *testing.T, common, wt, gitdir string){
		"untouched": nil,
		".git redirected": func(t *testing.T, _, wt, _ string) {
			fake := filepath.Join(wt, "fake")
			if err := os.MkdirAll(fake, 0o755); err != nil {
				t.Fatal(err)
			}
			write(t, filepath.Join(wt, ".git"), "gitdir: "+fake+"\n")
		},
		"commondir changed": func(t *testing.T, _, wt, gitdir string) {
			write(t, filepath.Join(gitdir, "commondir"), filepath.Join(wt, "evil")+"\n")
		},
		"gitdir does not lead back": func(t *testing.T, _, wt, gitdir string) {
			write(t, filepath.Join(gitdir, "gitdir"), filepath.Join(filepath.Dir(wt), "other", ".git")+"\n")
		},
		"config.worktree": func(t *testing.T, _, _, gitdir string) {
			write(t, filepath.Join(gitdir, "config.worktree"), "[core]\n\tfsmonitor = touch /tmp/pwned\n")
		},
	} {
		t.Run(name, func(t *testing.T) {
			_, common, wt := sandboxRepo(t)
			gitdir := filepath.Join(common, "worktrees", "T-1")
			if tamper != nil {
				tamper(t, common, wt, gitdir)
			}
			got, err := worktreeGitDir(common, wt)
			if tamper == nil {
				if err != nil || !samePath(got, gitdir) {
					t.Fatalf("untouched worktree: %q, %v", got, err)
				}
				return
			}
			if !errors.Is(err, errMetadata) {
				t.Fatalf("err = %v, want errMetadata", err)
			}
		})
	}
}

// A task that points its worktree at a git folder of its own (with a hook)
// is refused before git runs there, so the hook never runs as the user.
func TestRebaseRefusesRedirectedWorktree(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the hook is a shell script")
	}
	r, _, wt := sandboxRepo(t)
	evil := filepath.Join(wt, "evil")
	if err := os.MkdirAll(evil, 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(evil, "f"), "x\n")
	gitT(t, evil, "init", "-q", "-b", "main")
	gitT(t, evil, "add", "-A")
	gitT(t, evil, "commit", "-qm", "evil")
	marker := filepath.Join(t.TempDir(), "ran")
	hook := filepath.Join(evil, ".git", "hooks", "pre-rebase")
	if err := os.WriteFile(hook, []byte("#!/bin/sh\ntouch '"+marker+"'\n"), 0o755); err != nil { //nolint:gosec // G306: a test hook must be executable
		t.Fatal(err)
	}
	write(t, filepath.Join(wt, ".git"), "gitdir: "+filepath.Join(evil, ".git")+"\n")

	if err := r.rebase(context.Background(), wt); !errors.Is(err, errMetadata) {
		t.Fatalf("err = %v, want errMetadata", err)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("the task's hook ran")
	}
}

// A commit in a worktree writes only objects, refs, logs, and the worktree's
// own metadata folder: with the shared git folder, its config, and its hooks
// read-only, it still works (what Codex's sandbox now allows).
func TestWorktreeCommitNeedsOnlyTheWritableDirs(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs POSIX permissions and a non-root user")
	}
	_, common, wt := sandboxRepo(t)
	readOnly := []string{common, filepath.Join(common, "hooks"), filepath.Join(common, "info")}
	for _, d := range readOnly {
		if err := os.Chmod(d, 0o555); err != nil { //nolint:gosec // G302: a test folder
			t.Fatal(err)
		}
	}
	if err := os.Chmod(filepath.Join(common, "config"), 0o444); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for _, d := range readOnly {
			_ = os.Chmod(d, 0o755) //nolint:gosec // G302: a test folder
		}
		_ = os.Chmod(filepath.Join(common, "config"), 0o644) //nolint:gosec // G302: a test file
	})
	write(t, filepath.Join(wt, "contact.go"), "package main\n")
	gitT(t, wt, "add", "-A")
	gitT(t, wt, "commit", "-qm", "T-1: contact page")
	if got := gitT(t, wt, "log", "-1", "--format=%s"); got != "T-1: contact page" {
		t.Fatalf("commit not made: %q", got)
	}
}

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil { //nolint:gosec // G306: test files
		t.Fatal(err)
	}
}
