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
	if _, err := r.addWorktree(context.Background(), wt, "seniorkit/run/T-1"); err != nil {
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
// git folder itself, where config and hooks would run as the user, nor the
// refs of the user's own branches.
func TestCodexWritableLeavesGitConfigAndHooks(t *testing.T) {
	r, common, _ := sandboxRepo(t)
	dirs, gotCommon := codexWritable(context.Background(), r, t.TempDir())
	if !samePath(gotCommon, common) {
		t.Fatalf("common = %q, want %q", gotCommon, common)
	}
	for _, d := range dirs {
		for _, never := range []string{"", "hooks", "info", "refs", "refs/heads", "logs", "logs/refs", "logs/refs/heads"} {
			if samePath(d, filepath.Join(common, filepath.FromSlash(never))) {
				t.Errorf("%s is writable", d)
			}
		}
	}
	for _, sub := range []string{"objects", "refs/heads/seniorkit/run", "logs/refs/heads/seniorkit/run"} {
		if !slices.ContainsFunc(dirs, func(d string) bool { return samePath(d, filepath.Join(common, filepath.FromSlash(sub))) }) {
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

// The run rebases a task's commit in a worktree of its own, so nothing the
// session wrote to its worktree's git metadata is read: neither a .git
// pointing at a folder with a hook nor a planted half-done rebase.
func TestRebaseTaskIgnoresTheSessionsGitMetadata(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the hook is a shell script")
	}
	r, common, wt := sandboxRepo(t)
	start := gitT(t, r.Root, "rev-parse", "main")
	write(t, filepath.Join(wt, "contact.go"), "package main\n")
	gitT(t, wt, "add", "-A")
	gitT(t, wt, "commit", "-qm", "T-1: contact page")
	task := gitT(t, wt, "rev-parse", "HEAD")
	write(t, filepath.Join(r.Root, "mine.go"), "package main\n")
	gitT(t, r.Root, "add", "-A")
	gitT(t, r.Root, "commit", "-qm", "mine")
	mine := gitT(t, r.Root, "rev-parse", "HEAD")

	evil := filepath.Join(wt, "evil")
	if err := os.MkdirAll(evil, 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(evil, "f"), "x\n")
	gitT(t, evil, "init", "-q", "-b", "main")
	gitT(t, evil, "add", "-A")
	gitT(t, evil, "commit", "-qm", "evil")
	marker := filepath.Join(t.TempDir(), "ran")
	for _, name := range []string{"pre-rebase", "post-rewrite", "post-checkout"} {
		hook := filepath.Join(evil, ".git", "hooks", name)
		if err := os.WriteFile(hook, []byte("#!/bin/sh\ntouch '"+marker+"'\n"), 0o755); err != nil { //nolint:gosec // G306: a test hook must be executable
			t.Fatal(err)
		}
	}
	gitdir := filepath.Join(common, "worktrees", "T-1")
	if err := os.MkdirAll(filepath.Join(gitdir, "rebase-merge"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(gitdir, "rebase-merge", "head-name"), "refs/heads/main\n")
	write(t, filepath.Join(wt, ".git"), "gitdir: "+filepath.Join(evil, ".git")+"\n")

	proposal, err := r.taskCommit(context.Background(), "seniorkit/run/T-1", start)
	if err != nil || proposal != task {
		t.Fatalf("proposal %s, %v; want %s", proposal, err, task)
	}
	tip, err := r.rebaseTask(context.Background(), "seniorkit/run/T-1", proposal, start, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("the task's hook ran")
	}
	if got := gitT(t, r.Root, "rev-parse", tip+"^"); got != mine {
		t.Errorf("rebased onto %s, want the user's branch %s", got, mine)
	}
	if got := gitT(t, r.Root, "diff", "--name-only", task+"^", task); got != "contact.go" {
		t.Fatalf("task commit changed %q", got)
	}
	if got := gitT(t, r.Root, "diff", "--name-only", mine, tip); got != "contact.go" {
		t.Errorf("rebased commit changes %q, want the task's own change", got)
	}
	if got := gitT(t, r.Root, "rev-parse", "seniorkit/run/T-1"); got != tip {
		t.Errorf("task branch at %s, want %s", got, tip)
	}
	if got := gitT(t, r.Root, "rev-parse", "main"); got != mine {
		t.Errorf("the user's branch moved to %s", got)
	}
	if got := gitT(t, r.Root, "worktree", "list", "--porcelain"); strings.Count(got, "worktree ") != 2 {
		t.Errorf("the scratch worktree was left:\n%s", got)
	}
}

// A conflicting task is reported as a conflict, and its branch is left as
// the session made it.
func TestRebaseTaskConflict(t *testing.T) {
	r, _, wt := sandboxRepo(t)
	start := gitT(t, r.Root, "rev-parse", "main")
	write(t, filepath.Join(wt, "main.go"), "package task\n")
	gitT(t, wt, "commit", "-qam", "T-1")
	task := gitT(t, wt, "rev-parse", "HEAD")
	write(t, filepath.Join(r.Root, "main.go"), "package mine\n")
	gitT(t, r.Root, "commit", "-qam", "mine")
	if _, err := r.rebaseTask(context.Background(), "seniorkit/run/T-1", task, start, t.TempDir()); !errors.Is(err, errConflict) {
		t.Fatalf("err = %v, want errConflict", err)
	}
	if got := gitT(t, r.Root, "rev-parse", "seniorkit/run/T-1"); got != task {
		t.Errorf("task branch moved to %s", got)
	}
}

// A session can write its task's ref, so the run reads it only as a
// proposal: a symbolic ref (which would make git read and move the branch it
// names), a ref to something other than a commit, and a commit that does not
// descend from where the task started are all refused.
func TestTaskCommitRefusesForgedRefs(t *testing.T) {
	for name, forge := range map[string]func(t *testing.T, r repo, common, start string){
		"plain": nil,
		"symbolic": func(t *testing.T, r repo, _, _ string) {
			gitT(t, r.Root, "symbolic-ref", "refs/heads/seniorkit/run/T-1", "refs/heads/main")
		},
		"symbolic, written by hand": func(t *testing.T, _ repo, common, _ string) {
			write(t, filepath.Join(common, "refs", "heads", "seniorkit", "run", "T-1"), "ref: refs/heads/main\n")
		},
		"a blob": func(t *testing.T, r repo, common, _ string) {
			blob := gitT(t, r.Root, "rev-parse", "HEAD:main.go")
			write(t, filepath.Join(common, "refs", "heads", "seniorkit", "run", "T-1"), blob+"\n")
		},
		"another history": func(t *testing.T, r repo, _, _ string) {
			tree := gitT(t, r.Root, "rev-parse", "HEAD^{tree}")
			other := gitT(t, r.Root, "commit-tree", tree, "-m", "unrelated")
			gitT(t, r.Root, "update-ref", "refs/heads/seniorkit/run/T-1", other)
		},
	} {
		t.Run(name, func(t *testing.T) {
			r, common, wt := sandboxRepo(t)
			start := gitT(t, r.Root, "rev-parse", "main")
			write(t, filepath.Join(wt, "contact.go"), "package main\n")
			gitT(t, wt, "add", "-A")
			gitT(t, wt, "commit", "-qm", "T-1")
			task := gitT(t, wt, "rev-parse", "HEAD")
			if forge != nil {
				forge(t, r, common, start)
			}
			got, err := r.taskCommit(context.Background(), "seniorkit/run/T-1", start)
			if forge == nil {
				if err != nil || got != task {
					t.Fatalf("plain task ref: %s, %v", got, err)
				}
				return
			}
			if !errors.Is(err, errTaskRef) {
				t.Fatalf("got %s, %v; want errTaskRef", got, err)
			}
		})
	}
}

// Deleting a task's branch never follows a symbolic ref to another branch.
func TestRemoveWorktreeDoesNotFollowSymbolicRefs(t *testing.T) {
	r, _, wt := sandboxRepo(t)
	main := gitT(t, r.Root, "rev-parse", "main")
	gitT(t, r.Root, "symbolic-ref", "refs/heads/seniorkit/run/T-1", "refs/heads/main")
	r.removeWorktree(context.Background(), wt, "seniorkit/run/T-1", main)
	if got := gitT(t, r.Root, "rev-parse", "--verify", "refs/heads/main"); got != main {
		t.Fatalf("the user's branch is at %s, want %s", got, main)
	}
}

// A commit in a worktree writes only objects, its branch's ref and reflog,
// and the worktree's own metadata folder: with the rest of the shared git
// folder read-only (config, hooks, the refs of other branches), it still
// works (what Codex's sandbox now allows).
func TestWorktreeCommitNeedsOnlyTheWritableDirs(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs POSIX permissions and a non-root user")
	}
	r, common, wt := sandboxRepo(t)
	codexWritable(context.Background(), r, t.TempDir()) // makes the task branches' folders
	readOnly := []string{common, filepath.Join(common, "hooks"), filepath.Join(common, "info")}
	for _, d := range []string{"refs", "refs/heads", "refs/heads/seniorkit", "logs", "logs/refs", "logs/refs/heads", "logs/refs/heads/seniorkit"} {
		readOnly = append(readOnly, filepath.Join(common, filepath.FromSlash(d)))
	}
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

// What the run trusts (its status and rebase scratch) is never inside, or
// above, a folder a Codex session may write, with the default folders.
func TestTrustedFoldersOutsideCodexWritable(t *testing.T) {
	r, _, _ := sandboxRepo(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CACHE_HOME", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("GOCACHE", "")
	t.Setenv("GOMODCACHE", "")
	if runtime.GOOS == "windows" {
		t.Setenv("LocalAppData", filepath.Join(home, "AppData", "Local"))
		t.Setenv("AppData", filepath.Join(home, "AppData", "Roaming"))
	}
	opts := Options{Home: home}
	if err := opts.defaults(); err != nil {
		t.Fatal(err)
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		t.Fatal(err)
	}
	base, state := runDirs(opts, r.Root)
	for _, d := range []string{filepath.Join(cache, "go-build"), filepath.Join(cache, "pip"), filepath.Join(cache, "other-app"),
		filepath.Join(home, ".npm"), filepath.Join(home, ".cache", "pnpm"), filepath.Join(base, "worktrees", "T-1"), state} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	dirs, _ := codexWritable(context.Background(), r, home)
	if err := checkTrusted([]string{state, filepath.Join(state, "rebase")}, dirs); err != nil {
		t.Fatalf("%v\nwritable: %v", err, dirs)
	}
	for _, d := range dirs {
		for _, never := range []string{cache, opts.CacheDir, filepath.Join(cache, "other-app"), filepath.Join(home, ".cache"), home} {
			if samePath(d, never) {
				t.Errorf("%s is writable", d)
			}
		}
		if within(resolvePath(base), resolvePath(d)) {
			t.Errorf("%s holds every task's worktree", d)
		}
	}
	for _, want := range []string{filepath.Join(cache, "go-build"), filepath.Join(home, ".npm"), filepath.Join(home, ".cache", "pnpm")} {
		if !slices.ContainsFunc(dirs, func(d string) bool { return samePath(d, want) }) {
			t.Errorf("%s is not writable: %v", want, dirs)
		}
	}
}

// The run refuses to start when its own folders overlap a writable one, in
// either direction and through a symbolic link.
func TestCheckTrustedRefusesOverlap(t *testing.T) {
	tmp := t.TempDir()
	state := filepath.Join(tmp, "config", "seniorkit", "runs", "app-1")
	if err := os.MkdirAll(state, 0o700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(tmp, "link")
	if err := os.Symlink(filepath.Join(tmp, "config"), link); err != nil {
		t.Skip("no symbolic links here")
	}
	for writable, overlaps := range map[string]bool{
		filepath.Join(tmp, "config"): true, // above
		state:                        true, // the same
		filepath.Join(state, "rebase", "rebase-1", "no-hooks"): true, // inside
		link: true, // above, through a link
		filepath.Join(link, "seniorkit", "runs", "app-1", "x"):      true,  // inside, through a link
		filepath.Join(tmp, "config", "seniorkit", "runs", "app-10"): false, // a sibling with the same prefix
		filepath.Join(tmp, "cache"):                                 false,
	} {
		err := checkTrusted([]string{state}, []string{writable})
		if overlaps != (err != nil) {
			t.Errorf("%s: err = %v, want overlap %v", writable, err, overlaps)
		}
	}
}

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil { //nolint:gosec // G306: test files
		t.Fatal(err)
	}
}

// A project's tool caches are made before sessions start, so a first build
// in a session can write them; a cache outside the home is never made.
func TestMakeToolCaches(t *testing.T) {
	home, root := t.TempDir(), t.TempDir()
	cache := filepath.Join(home, "Library", "Caches")
	outside := filepath.Join(t.TempDir(), "elsewhere")
	t.Setenv("GOCACHE", filepath.Join(home, "gocache"))
	t.Setenv("GOMODCACHE", outside)
	for name, body := range map[string]string{"go.mod": "module x\n", "package.json": `{"devDependencies":{"@playwright/test":"1"}}`, "requirements.txt": ""} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	made := makeToolCaches(context.Background(), root, home, cache, []string{filepath.Join(home, ".cache"), cache})
	want := []string{filepath.Join(home, ".npm"), filepath.Join(cache, "ms-playwright"), filepath.Join(cache, "pip")}
	if _, err := exec.LookPath("go"); err == nil {
		want = append(want, filepath.Join(home, "gocache"))
	}
	for _, d := range want {
		if !slices.Contains(made, d) {
			t.Errorf("%s not made (made %v)", d, made)
		}
		if info, err := os.Stat(d); err != nil || !info.IsDir() {
			t.Errorf("%s: %v", d, err)
		}
	}
	if slices.Contains(made, outside) {
		t.Errorf("made %s outside the home", outside)
	}
	if _, err := os.Stat(outside); err == nil {
		t.Errorf("%s exists", outside)
	}
	if got := makeToolCaches(context.Background(), t.TempDir(), home, cache, nil); len(got) != 0 {
		t.Errorf("empty project made %v", got)
	}
}

func TestInsideCacheRoot(t *testing.T) {
	home := filepath.FromSlash("/home/u")
	roots := []string{filepath.FromSlash("/var/cache/u")}
	for d, want := range map[string]bool{
		"/home/u/.npm": true, "/var/cache/u/pip": true, "/home/u": false, "/var/cache/u": false,
		"/home/user2/x": false, "/home": false, "/": false, "/home/u/../v/x": false, "/var/cache/u/../../etc": false,
	} {
		if got := insideCacheRoot(filepath.FromSlash(d), home, roots); got != want {
			t.Errorf("insideCacheRoot(%s) = %v, want %v", d, got, want)
		}
	}
}
