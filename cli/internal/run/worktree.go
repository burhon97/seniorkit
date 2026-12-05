package run

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/burhon97/seniorkit/cli/internal/detect"
)

// errConflict means a task's changes do not apply on top of the work merged
// before it; its branch is kept for the user.
var errConflict = errors.New("its changes conflict with work merged before it")

func git(ctx context.Context, dir string, args ...string) (string, error) {
	return gitWith(ctx, dir, nil, args...)
}

// gitWith runs git with extra environment variables.
func gitWith(ctx context.Context, dir string, env []string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...) //nolint:gosec // G204: git with SeniorKit's own arguments
	cmd.Dir = dir
	if len(env) > 0 {
		cmd.Env = append(os.Environ(), env...)
	}
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		return out.String(), fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(errb.String()))
	}
	return strings.TrimSpace(out.String()), nil
}

// repo describes the user's checkout.
type repo struct {
	Root   string
	Branch string
}

func openRepo(ctx context.Context, dir string) (repo, error) {
	top, err := git(ctx, dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return repo{}, fmt.Errorf("%s is not a git repository: run /seniorkit:init to turn on git (checkpoints make every task undoable)", dir)
	}
	branch, err := git(ctx, top, "symbolic-ref", "--short", "HEAD")
	if err != nil {
		return repo{}, errors.New("HEAD is not on a branch: check out the branch to build on")
	}
	return repo{Root: top, Branch: branch}, nil
}

// clean reports whether the checkout has no uncommitted changes.
func (r repo) clean(ctx context.Context) (bool, error) {
	out, err := git(ctx, r.Root, "status", "--porcelain")
	return out == "", err
}

func (r repo) head(ctx context.Context) (string, error) { return git(ctx, r.Root, "rev-parse", "HEAD") }

// gitDir is the repository's shared git folder, the same from every worktree.
func (r repo) gitDir(ctx context.Context) (string, error) {
	return git(ctx, r.Root, "rev-parse", "--path-format=absolute", "--git-common-dir")
}

// ignoreScratch adds the agents' scratch folder to the repository's local
// exclude file (never committed), so no checkpoint picks it up.
func (r repo) ignoreScratch(ctx context.Context, name string) error {
	common, err := git(ctx, r.Root, "rev-parse", "--git-common-dir")
	if err != nil {
		return err
	}
	if !filepath.IsAbs(common) {
		common = filepath.Join(r.Root, common)
	}
	path := filepath.Join(common, "info", "exclude")
	data, _ := os.ReadFile(path) //nolint:gosec // G304: the repository's own exclude file
	line := "/" + name + "/"
	for l := range strings.SplitSeq(string(data), "\n") {
		if strings.TrimSpace(l) == line {
			return nil
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil { //nolint:gosec // G301: git's own directory
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644) //nolint:gosec // G302,G304: git's exclude file
	if err != nil {
		return err
	}
	if len(data) > 0 && !strings.HasSuffix(string(data), "\n") {
		line = "\n" + line
	}
	_, err = f.WriteString(line + "\n")
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

// addWorktree creates (or reuses) the task's worktree on its own branch and
// returns the commit the branch starts from ("" when it reuses a worktree a
// paused or crashed run left, whose start the run recorded then).
func (r repo) addWorktree(ctx context.Context, dir, branch string) (string, error) {
	if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
		return "", nil // a paused or crashed run left it: continue there
	}
	if err := os.MkdirAll(filepath.Dir(dir), 0o700); err != nil {
		return "", err
	}
	if _, err := git(ctx, r.Root, "rev-parse", "--verify", "--quiet", "refs/heads/"+branch); err == nil {
		start, err := r.taskCommit(ctx, branch, "")
		if err != nil {
			return "", err
		}
		_, err = git(ctx, r.Root, "worktree", "add", dir, branch)
		return start, err
	}
	start, err := r.head(ctx)
	if err != nil {
		return "", err
	}
	_, err = git(ctx, r.Root, "worktree", "add", "-b", branch, dir, start)
	return start, err
}

// removeWorktree deletes the task's worktree and branch. The folder is
// removed directly rather than with `git worktree remove`, which would read
// the worktree's git metadata, which the session could write. The branch is
// deleted only if it still holds commit, and never through a symbolic ref.
func (r repo) removeWorktree(ctx context.Context, dir, branch, commit string) {
	_ = os.RemoveAll(dir)
	_, _ = git(ctx, r.Root, "worktree", "prune")
	_, _ = git(ctx, r.Root, "update-ref", "-d", "--no-deref", "refs/heads/"+branch, commit)
}

// errTaskRef means a task's branch is not a plain branch of commits on top
// of where the task started, so its work is not merged.
var errTaskRef = errors.New("its branch was changed in a way a task's work cannot change it")

// taskCommit reads a task's branch as a proposal: the commit it names, after
// checking that it is a plain ref (a session can write the task branches'
// ref folder, and a symbolic ref there would make git read and move another
// branch through it), that it names a commit, and that the commit descends
// from start, where the run created the branch ("" skips that check).
func (r repo) taskCommit(ctx context.Context, branch, start string) (string, error) {
	ref := "refs/heads/" + branch
	fail := func(format string, args ...any) (string, error) {
		return "", fmt.Errorf("%w (%s %s)", errTaskRef, ref, fmt.Sprintf(format, args...))
	}
	if target, err := git(ctx, r.Root, "symbolic-ref", "-q", ref); err == nil {
		return fail("is a symbolic ref to %s", target)
	}
	out, err := git(ctx, r.Root, "for-each-ref", "--format=%(refname) %(objectname) %(objecttype) %(symref)", ref)
	if err != nil {
		return "", err
	}
	var commit string
	for line := range strings.Lines(out) {
		f := strings.Fields(line)
		if len(f) == 0 || f[0] != ref {
			continue
		}
		if len(f) != 3 {
			return fail("is a symbolic ref")
		}
		if f[2] != "commit" || !isObjectID(f[1]) {
			return fail("names a %s, not a commit", f[2])
		}
		commit = f[1]
	}
	if commit == "" {
		return fail("is missing")
	}
	if start != "" {
		if _, err := git(ctx, r.Root, "merge-base", "--is-ancestor", start, commit); err != nil {
			return fail("does not start where the task started, %s", abbrev(start))
		}
	}
	return commit, nil
}

// isObjectID reports a full hex SHA-1 or SHA-256 object id.
func isObjectID(s string) bool {
	if len(s) != 40 && len(s) != 64 {
		return false
	}
	for _, c := range s {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// ahead counts the commits of a task that the user's branch does not have.
func (r repo) ahead(ctx context.Context, commit string) (int, error) {
	out, err := git(ctx, r.Root, "rev-list", "--count", r.Branch+".."+commit)
	if err != nil {
		return 0, err
	}
	var n int
	_, err = fmt.Sscan(out, &n)
	return n, err
}

// rebaseTask puts the task's commits on top of the user's branch, so history
// stays linear and every task is one checkpoint that /seniorkit:build undo
// can revert, and returns the rebased commit; the task branch moves there,
// the user's branch does not move yet. It never runs git in the task's own
// worktree or with its git metadata, which the session could write: it
// rebases in a new detached worktree under scratch, made from the task
// branch's commit (old, read by taskCommit), with hooks, fsmonitor, and the
// system config off. Only the commits after start, where the run created the
// branch, are replayed ("" replays all the user's branch lacks).
func (r repo) rebaseTask(ctx context.Context, branch, old, start, scratch string) (string, error) {
	if err := os.MkdirAll(scratch, 0o700); err != nil {
		return "", err
	}
	tmp, err := os.MkdirTemp(scratch, "rebase-")
	if err != nil {
		return "", err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	hooks := filepath.Join(tmp, "no-hooks")
	if err := os.Mkdir(hooks, 0o700); err != nil {
		return "", err
	}
	safe := func(dir string, args ...string) (string, error) {
		return gitWith(ctx, dir, []string{"GIT_CONFIG_NOSYSTEM=1"},
			append([]string{"-c", "core.hooksPath=" + hooks, "-c", "core.fsmonitor=false"}, args...)...)
	}
	wt := filepath.Join(tmp, "wt")
	if _, err := safe(r.Root, "worktree", "add", "--detach", wt, old); err != nil {
		return "", err
	}
	defer func() {
		_, _ = safe(r.Root, "worktree", "remove", "--force", wt)
		_, _ = safe(r.Root, "worktree", "prune")
	}()
	rebase := []string{"rebase", r.Branch}
	if start != "" {
		rebase = []string{"rebase", "--onto", r.Branch, start}
	}
	if _, err := safe(wt, rebase...); err != nil {
		_, _ = safe(wt, "rebase", "--abort") // the rebase this function started
		return "", errConflict
	}
	tip, err := safe(wt, "rev-parse", "--verify", "HEAD^{commit}")
	if err != nil {
		return "", err
	}
	// Move the task branch itself (never what a symbolic ref names), and only
	// if it is still where it was rebased from.
	if _, err := safe(r.Root, "update-ref", "--no-deref", "refs/heads/"+branch, tip, old); err != nil {
		return "", err
	}
	return tip, nil
}

// errMetadata means a task's worktree no longer points at the repository's
// own git folders.
var errMetadata = errors.New("its git metadata was changed")

// worktreeGitDir returns the per-worktree git folder of the worktree at wt
// (for Codex's sandbox to allow) after checking that a session did not
// redirect it: wt/.git must name
// <common>/worktrees/<name>, whose commondir must lead back to common and
// whose gitdir must lead back to wt/.git, with no per-worktree config. A
// session can write wt/.git, and through it would otherwise get another
// folder made writable.
func worktreeGitDir(common, wt string) (string, error) {
	fail := func(format string, a ...any) (string, error) {
		return "", fmt.Errorf("%w (%s)", errMetadata, fmt.Sprintf(format, a...))
	}
	same := func(a, b string) bool {
		ra, errA := filepath.EvalSymlinks(a)
		rb, errB := filepath.EvalSymlinks(b)
		return errA == nil && errB == nil && ra == rb
	}
	// pointer reads a one-line git pointer file, resolved against base.
	pointer := func(path, prefix, base string) (string, bool) {
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() {
			return "", false
		}
		data, err := os.ReadFile(path) //nolint:gosec // G304: a git metadata file of the task's worktree
		if err != nil {
			return "", false
		}
		v, ok := strings.CutPrefix(strings.TrimSpace(string(data)), prefix)
		if !ok || v == "" || strings.ContainsAny(v, "\n\r") {
			return "", false
		}
		if !filepath.IsAbs(v) {
			v = filepath.Join(base, v)
		}
		return filepath.Clean(v), true
	}
	dotgit := filepath.Join(wt, ".git")
	gitdir, ok := pointer(dotgit, "gitdir: ", wt)
	if !ok {
		return fail("%s is not a gitdir file", dotgit)
	}
	if info, err := os.Lstat(gitdir); err != nil || !info.IsDir() {
		return fail("%s is not a folder", gitdir)
	}
	if !same(filepath.Dir(gitdir), filepath.Join(common, "worktrees")) {
		return fail("%s points outside %s", dotgit, filepath.Join(common, "worktrees"))
	}
	if c, ok := pointer(filepath.Join(gitdir, "commondir"), "", gitdir); !ok || !same(c, common) {
		return fail("%s/commondir does not lead to %s", gitdir, common)
	}
	if back, ok := pointer(filepath.Join(gitdir, "gitdir"), "", gitdir); !ok || !same(back, dotgit) {
		return fail("%s/gitdir does not lead back to %s", gitdir, dotgit)
	}
	if _, err := os.Lstat(filepath.Join(gitdir, "config.worktree")); !errors.Is(err, os.ErrNotExist) {
		return fail("%s has a config.worktree", gitdir)
	}
	return gitdir, nil
}

// fastForward moves the user's branch to a commit of the rebased task branch.
func (r repo) fastForward(ctx context.Context, commit string) error {
	_, err := git(ctx, r.Root, "merge", "--ff-only", "--end-of-options", commit)
	return err
}

// rollbackTimeout bounds the git commands that undo a merge.
const rollbackTimeout = 30 * time.Second

// rollback undoes a fast-forward from before to after when the merged
// result fails the checks; the task's commits stay on its branch. It never
// discards the user's work: it refuses when the branch moved since (a commit
// made while the checks ran), and `reset --keep` keeps uncommitted edits,
// failing instead when one is in a file the task changed. It runs to the end
// even when ctx is cancelled, so Ctrl-C does not leave an unchecked merge.
func (r repo) rollback(ctx context.Context, before, after string) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), rollbackTimeout)
	defer cancel()
	head, err := r.head(ctx)
	if err != nil {
		return err
	}
	if head != after {
		return errors.New("your branch changed while the checks ran")
	}
	if _, err := git(ctx, r.Root, "reset", "--keep", before); err != nil {
		return errors.New("you changed files it also changed while the checks ran")
	}
	return nil
}

// changedFiles lists the files changed between two commits.
func (r repo) changedFiles(ctx context.Context, from, to string) []string {
	out, err := git(ctx, r.Root, "diff", "--name-only", from, to)
	if err != nil || out == "" {
		return nil
	}
	return strings.Split(out, "\n")
}

// copyLocalEnv copies the untracked env files (they hold the user's local
// secrets and settings) from each package directory into the worktree, so
// the agents can run the app. They stay ignored, so nothing commits them.
func (r repo) copyLocalEnv(ctx context.Context, dirs []string, wt string) error {
	for _, d := range dirs {
		matches, _ := filepath.Glob(filepath.Join(r.Root, d, ".env*"))
		for _, m := range matches {
			rel, _ := filepath.Rel(r.Root, m)
			if _, err := git(ctx, r.Root, "ls-files", "--error-unmatch", rel); err == nil {
				continue // tracked, so the worktree has it
			}
			if fi, err := os.Stat(m); err != nil || !fi.Mode().IsRegular() {
				continue
			}
			if err := copyFile(m, filepath.Join(wt, rel)); err != nil {
				return err
			}
		}
	}
	return nil
}

func copyFile(from, to string) error {
	src, err := os.Open(from) //nolint:gosec // G304: an env file under the project root
	if err != nil {
		return err
	}
	defer func() { _ = src.Close() }()
	if err := os.MkdirAll(filepath.Dir(to), 0o700); err != nil {
		return err
	}
	dst, err := os.OpenFile(to, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600) //nolint:gosec // G304: inside SeniorKit's worktree
	if err != nil {
		return err
	}
	if _, err := io.Copy(dst, src); err != nil {
		_ = dst.Close()
		return err
	}
	return dst.Close()
}

// installCommand is how to install a package's dependencies from its
// lockfile, by package manager; nil when nothing is needed (Go) or known.
func installCommand(f detect.Facets, dir string) []string {
	has := func(name string) bool { _, err := os.Stat(filepath.Join(dir, name)); return err == nil }
	switch {
	case f.Has("package_manager", "pnpm"):
		return []string{"pnpm", "install", "--frozen-lockfile"}
	case f.Has("package_manager", "yarn"):
		return []string{"yarn", "install", "--frozen-lockfile"}
	case f.Has("package_manager", "bun"):
		return []string{"bun", "install", "--frozen-lockfile"}
	case f.Has("package_manager", "npm") || (f.Has("language", "typescript") && has("package.json")):
		if has("package-lock.json") {
			return []string{"npm", "ci"}
		}
		return []string{"npm", "install"}
	case f.Has("package_manager", "uv"):
		return []string{"uv", "sync"}
	case f.Has("package_manager", "poetry"):
		return []string{"poetry", "install"}
	case f.Has("package_manager", "pdm"):
		return []string{"pdm", "install"}
	case f.Has("package_manager", "pipenv"):
		return []string{"pipenv", "install", "--dev"}
	}
	return nil
}

// missingDeps lists the JavaScript packages of the checkout with no
// node_modules (in the package or, for hoisted workspaces, at the root).
// The project's checks run in the checkout after every merge, so without
// them every task would fail to merge after its agents spent the usage.
func missingDeps(scopes []detect.Workspace, root string) []string {
	var out []string
	for _, w := range scopes {
		pkg := filepath.Join(root, filepath.FromSlash(w.Dir))
		argv := installCommand(w.Facets, pkg)
		if argv == nil || !slices.Contains([]string{"npm", "pnpm", "yarn", "bun"}, argv[0]) {
			continue
		}
		if _, err := os.Stat(filepath.Join(pkg, "node_modules")); err == nil {
			continue
		}
		if _, err := os.Stat(filepath.Join(root, "node_modules")); err == nil {
			continue
		}
		cmd := strings.Join(argv, " ")
		if w.Dir != "" {
			cmd = "cd " + w.Dir + " && " + cmd
		}
		out = append(out, cmd)
	}
	return out
}

// install installs each package's dependencies in dir (a worktree or the
// user's checkout).
func install(ctx context.Context, scopes []detect.Workspace, dir string, log io.Writer) error {
	for _, w := range scopes {
		pkg := filepath.Join(dir, filepath.FromSlash(w.Dir))
		argv := installCommand(w.Facets, pkg)
		if argv == nil {
			continue
		}
		cmd := exec.CommandContext(ctx, argv[0], argv[1:]...) //nolint:gosec // G204: a fixed package-manager command
		cmd.Dir = pkg
		cmd.Stdout, cmd.Stderr = log, log
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("%s in %s: %w", strings.Join(argv, " "), pkg, err)
		}
	}
	return nil
}

// touchesDependencies reports whether a change touched a manifest or
// lockfile, so the user's checkout needs a fresh install after a merge.
func touchesDependencies(files []string) bool {
	for _, f := range files {
		switch filepath.Base(f) {
		case "package.json", "package-lock.json", "pnpm-lock.yaml", "yarn.lock", "bun.lockb", "bun.lock",
			"pyproject.toml", "uv.lock", "poetry.lock", "pdm.lock", "Pipfile", "Pipfile.lock", "requirements.txt":
			return true
		}
	}
	return false
}
