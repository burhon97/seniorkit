// Package hook implements the checks behind `seniorkit hook <name>`, which
// the generated Claude Code hooks (and the optional git pre-commit hook)
// call. Policy: block on a detected secret, failing verify commands, or
// vulnerable dependencies; warn and allow when the hook itself cannot run.
package hook

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// maxInput bounds the hook payload read from stdin.
const maxInput = 16 << 20

// Input is the hook payload (the fields SeniorKit uses). Claude Code and
// Codex send the same shape; ParseInput maps Codex's shell tools to Bash.
type Input struct {
	Cwd           string    `json:"cwd"`
	HookEventName string    `json:"hook_event_name"`
	ToolName      string    `json:"tool_name"`
	ToolInput     ToolInput `json:"tool_input"`
}

// ToolInput covers Write, Edit, MultiEdit, NotebookEdit, and Bash (Claude
// Code), and Bash and apply_patch (Codex). Command is the shell command, or
// the patch text for apply_patch.
type ToolInput struct {
	FilePath     string `json:"file_path"`
	Content      string `json:"content"`
	NewString    string `json:"new_string"`
	Edits        []Edit `json:"edits"`
	NotebookPath string `json:"notebook_path"`
	NewSource    string `json:"new_source"`
	Command      string `json:"-"`

	RawCommand json.RawMessage `json:"command"`
	Input      string          `json:"input"` // apply_patch, older form
	Patch      string          `json:"patch"` // apply_patch, older form
}

// ApplyPatch is Codex's file-change tool.
const ApplyPatch = "apply_patch"

// codexShellTools are names Codex has used for running a command.
var codexShellTools = map[string]bool{"shell": true, "local_shell": true, "exec_command": true, "unified_exec": true, "container.exec": true}

// Edit is one MultiEdit replacement.
type Edit struct {
	NewString string `json:"new_string"`
}

// ParseInput reads one hook payload.
func ParseInput(r io.Reader) (*Input, error) {
	data, err := io.ReadAll(io.LimitReader(r, maxInput+1))
	if err != nil {
		return nil, fmt.Errorf("read hook input: %w", err)
	}
	if len(data) > maxInput {
		return nil, errors.New("hook input exceeds 16 MiB")
	}
	var in Input
	if err := json.Unmarshal(data, &in); err != nil {
		return nil, fmt.Errorf("parse hook input: %w", err)
	}
	if in.ToolName == "" {
		return nil, errors.New("hook input has no tool_name")
	}
	if codexShellTools[in.ToolName] {
		in.ToolName = "Bash"
	}
	in.ToolInput.Command = commandText(in.ToolInput.RawCommand)
	if in.ToolName == ApplyPatch && in.ToolInput.Command == "" {
		in.ToolInput.Command = cmp.Or(in.ToolInput.Input, in.ToolInput.Patch)
	}
	return &in, nil
}

// commandText reads a command sent as a string or as an argv array; for
// ["bash", "-lc", "git commit ..."] it is the script.
func commandText(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var argv []string
	if json.Unmarshal(raw, &argv) != nil || len(argv) == 0 {
		return ""
	}
	if len(argv) >= 3 && slices.Contains([]string{"-c", "-lc", "-ic"}, argv[len(argv)-2]) {
		return argv[len(argv)-1]
	}
	return strings.Join(argv, " ")
}

// Root is the project directory: $CLAUDE_PROJECT_DIR, else the hook's cwd,
// else the process working directory.
func (in *Input) Root() string {
	if d := os.Getenv("CLAUDE_PROJECT_DIR"); d != "" {
		return d
	}
	if in != nil && in.Cwd != "" {
		return in.Cwd
	}
	wd, _ := os.Getwd()
	return wd
}

// relPath reports p relative to root with slashes, or p itself when it is
// outside root.
func relPath(root, p string) string {
	if !filepath.IsAbs(p) {
		return filepath.ToSlash(filepath.Clean(p))
	}
	rel, err := filepath.Rel(root, p)
	if err != nil || strings.HasPrefix(rel, "..") {
		return filepath.ToSlash(p)
	}
	return filepath.ToSlash(rel)
}

// Commit describes the git commit a Bash command makes, if any.
type Commit struct {
	// All is set for `git commit -a`: unstaged tracked changes are included.
	All bool
	// AddAll is set when the same command line runs `git add .` or `-A`, so
	// every unstaged and untracked file will be part of the commit.
	AddAll bool
	// AddPaths are the pathspecs of a `git add <path>...` in the same
	// command line: those files join the commit too.
	AddPaths []string
}

// adds reports whether files not yet staged when the hook runs will be
// part of the commit.
func (c Commit) adds() bool { return c.AddAll || len(c.AddPaths) > 0 }

// ParseCommit reports whether a shell command line runs `git commit`. It is
// a conservative tokenizer, not a shell parser: it errs toward seeing a
// commit, which only costs running the checks.
func ParseCommit(cmd string) (Commit, bool) {
	var c Commit
	found := false
	for _, seg := range splitCommands(cmd) {
		sub, args := gitSubcommand(strings.Fields(seg))
		switch sub {
		case "add", "stage":
			for _, a := range args {
				switch {
				case a == "-A" || a == "--all" || a == "-u" || a == "--update" || a == "." || a == ":/" || a == "*",
					strings.ContainsAny(a, `"'\`): // quoting this tokenizer cannot split safely: scan everything
					c.AddAll = true
				case strings.HasPrefix(a, "-"):
				default:
					c.AddPaths = append(c.AddPaths, a)
				}
			}
		case "commit":
			found = true
			for _, a := range args {
				if a == "--all" || (strings.HasPrefix(a, "-") && !strings.HasPrefix(a, "--") && strings.ContainsRune(a, 'a')) {
					c.All = true
				}
			}
		}
	}
	return c, found
}

func splitCommands(cmd string) []string {
	return strings.FieldsFunc(cmd, func(r rune) bool {
		return r == ';' || r == '&' || r == '|' || r == '\n' || r == '(' || r == ')'
	})
}

// gitSubcommand returns the git subcommand of a simple command and its
// arguments, skipping env assignments and git's global options.
func gitSubcommand(f []string) (string, []string) {
	i := 0
	for i < len(f) && strings.Contains(f[i], "=") && !strings.HasPrefix(f[i], "-") {
		i++ // FOO=bar git commit
	}
	if i < len(f) && (f[i] == "command" || f[i] == "exec" || f[i] == "env") {
		i++
	}
	if i >= len(f) || filepath.Base(f[i]) != "git" {
		return "", nil
	}
	for i++; i < len(f); i++ {
		switch a := f[i]; {
		case a == "-C" || a == "-c" || a == "--git-dir" || a == "--work-tree" || a == "--namespace":
			i++ // option with a separate value
		case strings.HasPrefix(a, "-"):
		default:
			return a, f[i+1:]
		}
	}
	return "", nil
}
