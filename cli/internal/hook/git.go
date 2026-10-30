package hook

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"path"
	"strconv"
	"strings"
)

// git runs a git command in dir and returns stdout.
func git(ctx context.Context, dir string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir, "--no-pager"}, args...)...) //nolint:gosec // G204: fixed git subcommands; dir is the project root
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return out, nil
}

// addedLines maps each file to its added lines, keyed by new line number,
// parsed from `git diff -U0` output.
type addedLines map[string]map[int]string

func parseDiff(diff []byte, into addedLines) {
	var file string
	line := 0
	for raw := range bytes.SplitSeq(diff, []byte("\n")) {
		s := string(raw)
		switch {
		case strings.HasPrefix(s, "+++ "):
			file = ""
			if p, ok := strings.CutPrefix(s, "+++ b/"); ok {
				file = p
			}
		case strings.HasPrefix(s, "@@ "):
			line = hunkStart(s)
		case file != "" && strings.HasPrefix(s, "+"):
			if into[file] == nil {
				into[file] = map[int]string{}
			}
			into[file][line] = s[1:]
			line++
		case strings.HasPrefix(s, " "):
			line++
		}
	}
}

// hunkStart parses the new-file start line of "@@ -a,b +c,d @@".
func hunkStart(h string) int {
	_, rest, ok := strings.Cut(h, " +")
	if !ok {
		return 0
	}
	num, _, _ := strings.Cut(rest, " ")
	num, _, _ = strings.Cut(num, ",")
	n, _ := strconv.Atoi(num)
	return n
}

// changedFiles lists paths in the commit: staged ones, plus unstaged tracked
// and untracked ones when the command will add them.
func changedFiles(ctx context.Context, root string, c Commit) ([]string, error) {
	out, err := git(ctx, root, "diff", "--cached", "--name-only", "-z", "--diff-filter=ACMR")
	if err != nil {
		return nil, err
	}
	files := splitZ(out)
	if c.All || c.adds() {
		out, err := git(ctx, root, append([]string{"diff", "--name-only", "-z", "--diff-filter=ACMR"}, c.pathspec()...)...)
		if err != nil {
			return nil, err
		}
		files = append(files, splitZ(out)...)
	}
	if c.adds() {
		out, err := git(ctx, root, append([]string{"ls-files", "--others", "--exclude-standard", "-z"}, c.addPathspec()...)...)
		if err != nil {
			return nil, err
		}
		files = append(files, splitZ(out)...)
	}
	return dedupe(files), nil
}

// pathspec limits unstaged changes to what the commit will include: all of
// them for `commit -a` or `add -A`, else only the paths given to `git add`.
func (c Commit) pathspec() []string {
	if c.All || c.AddAll {
		return nil
	}
	return c.addPathspec()
}

// addPathspec limits untracked files to the paths given to `git add`.
func (c Commit) addPathspec() []string {
	if c.AddAll {
		return nil
	}
	return append([]string{"--"}, c.AddPaths...)
}

func splitZ(b []byte) []string {
	var out []string
	for p := range bytes.SplitSeq(b, []byte{0}) {
		if len(p) > 0 {
			out = append(out, string(p))
		}
	}
	return out
}

func dedupe(s []string) []string {
	seen := map[string]bool{}
	out := s[:0]
	for _, v := range s {
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}

// touches reports whether any changed file matches one of names (a base
// name such as go.mod, or a slash path).
func touches(changed, names []string) bool {
	for _, f := range changed {
		for _, n := range names {
			if f == n || path.Base(f) == n {
				return true
			}
		}
	}
	return false
}
