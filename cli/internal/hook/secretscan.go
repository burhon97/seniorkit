package hook

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/burhon97/seniorkit/cli/internal/scan"
	"github.com/burhon97/seniorkit/cli/internal/secrets"
)

// maxUntracked bounds how many untracked files a `git add && git commit`
// scan reads.
const maxUntracked = 2000

// SecretScan blocks a Write/Edit (or a Codex apply_patch) whose new content, or a git commit whose
// changes, contain a likely secret.
func SecretScan(ctx context.Context, in *Input) Result {
	root := in.Root()
	var res Result
	sc := loadScanner(root, &res)

	var findings []secrets.Finding
	what := "write"
	ti := in.ToolInput
	switch in.ToolName {
	case "Write":
		findings = sc.ScanFile(relPath(root, ti.FilePath), []byte(ti.Content))
	case "Edit":
		findings = noLines(sc.ScanFile(relPath(root, ti.FilePath), []byte(ti.NewString)))
	case "MultiEdit":
		var b strings.Builder
		for _, e := range ti.Edits {
			b.WriteString(e.NewString)
			b.WriteByte('\n')
		}
		findings = noLines(sc.ScanFile(relPath(root, ti.FilePath), []byte(b.String())))
	case "NotebookEdit":
		findings = noLines(sc.ScanFile(relPath(root, ti.NotebookPath), []byte(ti.NewSource)))
	case ApplyPatch:
		for _, f := range parsePatch(ti.Command) {
			fs := sc.ScanFile(relPath(root, f.Path), []byte(f.Added))
			if !f.New {
				fs = noLines(fs)
			}
			findings = append(findings, fs...)
		}
	case "Bash":
		findings = sc.ScanCommand(ti.Command)
		if c, ok := ParseCommit(ti.Command); ok {
			what = "commit"
			r, fs := scanCommit(ctx, root, sc, c)
			res.merge(r)
			findings = append(findings, fs...)
		}
	default:
		return res
	}
	if len(findings) > 0 {
		res.block(secretMessage(what, findings))
	}
	return res
}

// ScanStaged is the git pre-commit variant: it scans what is staged.
func ScanStaged(ctx context.Context, root string) Result {
	var res Result
	sc := loadScanner(root, &res)
	r, findings := scanCommit(ctx, root, sc, Commit{})
	res.merge(r)
	if len(findings) > 0 {
		res.block(secretMessage("commit", findings))
	}
	return res
}

// loadScanner returns the project's scanner. An allowlist that cannot be
// read is no reason to skip the scan: it scans with no allowlist entries,
// which only blocks more, and says how to fix the file.
func loadScanner(root string, res *Result) *secrets.Scanner {
	sc, err := secrets.Load(root)
	if err != nil {
		res.warn("%v: scanning with no allowlist entries until it is fixed (it must be valid YAML, and every entry needs a path and a reason)", err)
	}
	return sc
}

func scanCommit(ctx context.Context, root string, sc *secrets.Scanner, c Commit) (Result, []secrets.Finding) {
	var res Result
	files, err := changedFiles(ctx, root, c)
	if err != nil {
		res.warn("could not list the files in this commit, secret scan skipped: %v", err)
		return res, nil
	}
	var env []string
	for _, f := range files {
		if sc.IsLocalEnvFile(f) {
			env = append(env, f)
		}
	}
	if len(env) > 0 {
		res.block(fmt.Sprintf("SeniorKit blocked this commit: it includes local env file(s) %s, which hold secrets.\n"+
			"Unstage them (`git restore --staged <file>`), add them to .gitignore, and commit a .env.example with placeholder values instead.",
			strings.Join(env, ", ")))
	}

	// diff returns added lines; pathspec (starting with "--") goes last.
	diff := func(cached bool, pathspec []string) ([]byte, error) {
		args := []string{"-c", "core.quotePath=false", "diff", "-U0", "--no-color", "--no-ext-diff", "--src-prefix=a/", "--dst-prefix=b/"}
		if cached {
			args = append(args, "--cached")
		}
		return git(ctx, root, append(args, pathspec...)...)
	}
	added := addedLines{}
	staged, err := diff(true, nil)
	if err != nil {
		res.warn("could not read the staged diff, secret scan skipped: %v", err)
		return res, nil
	}
	parseDiff(staged, added)
	if c.All || c.adds() {
		if unstaged, err := diff(false, c.pathspec()); err == nil {
			parseDiff(unstaged, added)
		} else {
			res.warn("could not read unstaged changes: %v", err)
		}
	}

	var findings []secrets.Finding
	for file, lines := range added {
		for n, text := range lines {
			for _, f := range sc.ScanFile(file, []byte(text)) {
				f.Line = n
				findings = append(findings, f)
			}
		}
	}
	if c.adds() {
		findings = append(findings, scanUntracked(ctx, root, sc, c, &res)...)
	}
	slices.SortFunc(findings, func(a, b secrets.Finding) int {
		return cmp.Or(cmp.Compare(a.File, b.File), cmp.Compare(a.Line, b.Line))
	})
	return res, findings
}

func scanUntracked(ctx context.Context, root string, sc *secrets.Scanner, c Commit, res *Result) []secrets.Finding {
	out, err := git(ctx, root, append([]string{"ls-files", "--others", "--exclude-standard", "-z"}, c.addPathspec()...)...)
	if err != nil {
		res.warn("could not list untracked files: %v", err)
		return nil
	}
	var findings []secrets.Finding
	for i, f := range splitZ(out) {
		if i >= maxUntracked {
			res.warn("more than %d untracked files; only the first %d were scanned", maxUntracked, maxUntracked)
			break
		}
		p := filepath.Join(root, filepath.FromSlash(f))
		info, err := os.Lstat(p)
		if err != nil || !info.Mode().IsRegular() || info.Size() > scan.MaxReadSize {
			continue
		}
		data, err := os.ReadFile(p) //nolint:gosec // G304: a file git lists inside the project
		if err != nil {
			continue
		}
		findings = append(findings, sc.ScanFile(f, data)...)
	}
	return findings
}

// noLines drops line numbers that are relative to an edit snippet, not the file.
func noLines(fs []secrets.Finding) []secrets.Finding {
	for i := range fs {
		fs[i].Line = 0
	}
	return fs
}

func secretMessage(what string, fs []secrets.Finding) string {
	var b strings.Builder
	fmt.Fprintf(&b, "SeniorKit blocked this %s: it contains what looks like a secret.\n", what)
	for _, f := range fs {
		fmt.Fprintf(&b, "  - %s\n", f)
	}
	b.WriteString("Read the value from an environment variable instead and add the variable name (not the value) to .env.example.\n")
	fmt.Fprintf(&b, "If it is not a secret, add `%s` to that line or an entry with a reason to %s.", secrets.InlineAllow, secrets.AllowFile)
	return b.String()
}

// ScanRange scans what the commits from..to add: local env files and
// likely secrets on added lines. `seniorkit run` checks each task before it
// lands, because an unattended session may run without the agent's hooks
// (Codex skips project hooks the user has not trusted yet).
func ScanRange(ctx context.Context, root, from, to string) Result {
	var res Result
	sc, err := secrets.Load(root)
	if err != nil {
		res.warn("secret scan skipped: %v", err)
		return res
	}
	names, err := git(ctx, root, "-c", "core.quotePath=false", "diff", "--name-only", "--diff-filter=AM", "-z", "--end-of-options", from, to, "--")
	if err != nil {
		res.warn("could not list the changed files, secret scan skipped: %v", err)
		return res
	}
	var env []string
	for _, f := range splitZ(names) {
		if sc.IsLocalEnvFile(f) {
			env = append(env, f)
		}
	}
	if len(env) > 0 {
		res.block(fmt.Sprintf("SeniorKit blocked this change: it includes local env file(s) %s, which hold secrets.", strings.Join(env, ", ")))
	}
	diff, err := git(ctx, root, "-c", "core.quotePath=false", "diff", "-U0", "--no-color", "--no-ext-diff", "--src-prefix=a/", "--dst-prefix=b/", "--end-of-options", from, to, "--")
	if err != nil {
		res.warn("could not read the diff, secret scan skipped: %v", err)
		return res
	}
	added := addedLines{}
	parseDiff(diff, added)
	var findings []secrets.Finding
	for file, lines := range added {
		for n, text := range lines {
			for _, f := range sc.ScanFile(file, []byte(text)) {
				f.Line = n
				findings = append(findings, f)
			}
		}
	}
	if len(findings) > 0 {
		res.block(secretMessage("change", findings))
	}
	return res
}
