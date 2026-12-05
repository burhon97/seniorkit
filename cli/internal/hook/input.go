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

// shells take a script after a -c style flag.
var shells = map[string]bool{"sh": true, "bash": true, "zsh": true, "dash": true, "ksh": true, "mksh": true, "ash": true, "fish": true}

// commandText reads a command sent as a string or as an argv array; for
// ["bash", "-lc", "git commit ..."] it is the script, also when arguments
// for the script follow it (["bash", "-c", "git commit ...", "bash"]).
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
	if shells[strings.TrimSuffix(filepath.Base(argv[0]), ".exe")] {
		for i := 1; i+1 < len(argv); i++ {
			if a := argv[i]; strings.HasPrefix(a, "-") && !strings.HasPrefix(a, "--") && strings.HasSuffix(a, "c") {
				return argv[i+1]
			}
		}
	}
	// Any other program: quote each argument, so a script passed on
	// (["env", "bash", "-c", "git commit -m x"]) stays one word that
	// ParseCommit reads again as a script.
	quoted := make([]string, len(argv))
	for i, a := range argv {
		quoted[i] = shellQuote(a)
	}
	return strings.Join(quoted, " ")
}

// shellQuote returns s as one shell word: unchanged when it holds only
// characters the shell leaves alone, else in single quotes.
func shellQuote(s string) string {
	if s != "" && strings.Trim(s, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_@%+=:,./-") == "" {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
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
// commit, which only costs running the checks. It sees through quoting
// ("git" commit), wrappers (sudo, time, env), shell keywords (then, do, {),
// scripts passed to a shell (sh -c '...', eval), and command substitutions
// ($(...) and backticks, also inside quotes).
func ParseCommit(cmd string) (Commit, bool) {
	return parseCommit(cmd, 0)
}

// maxScriptDepth bounds how deep ParseCommit follows sh -c '...' scripts.
const maxScriptDepth = 4

func parseCommit(cmd string, depth int) (Commit, bool) {
	var c Commit
	found := false
	for _, words := range shellCommands(cmd) {
		sub, args, alias := gitSubcommand(words)
		nested := scripts(words)
		if alias != "" {
			nested = append(nested, alias) // git -c alias.x='!git commit' x
		}
		if depth < maxScriptDepth {
			for _, script := range nested {
				if sub, ok := parseCommit(script, depth+1); ok || sub.adds() {
					found = found || ok
					c.All = c.All || sub.All
					c.AddAll = c.AddAll || sub.AddAll
					c.AddPaths = append(c.AddPaths, sub.AddPaths...)
				}
			}
		} else if alias != "" {
			found = true // too deep to follow: err toward a commit
		}
		switch sub {
		case "add", "stage":
			for _, a := range args {
				if !strings.HasPrefix(a.text, "-") || len(a.text) == 1 || a.text == "-A" || a.text == "--all" || a.text == "-u" || a.text == "--update" {
					c.addPath(a)
				}
			}
		case "commit":
			found = true
			c.commitArgs(args)
		}
	}
	return c, found
}

// addPath records a pathspec whose files join the commit. Anything this
// tokenizer cannot resolve the way the shell would (quotes, globs,
// variables) means every file is scanned.
func (c *Commit) addPath(a word) {
	switch t := a.text; {
	case t == "-A" || t == "--all" || t == "-u" || t == "--update" || t == "." || t == ":/" || t == "*",
		a.quoted, strings.ContainsAny(t, "*?[$~`"):
		c.AddAll = true
	default:
		c.AddPaths = append(c.AddPaths, t)
	}
}

// commitValueFlags are the `git commit` options whose value is the next word.
var commitValueFlags = map[string]bool{
	"--message": true, "--file": true, "--author": true, "--date": true, "--reuse-message": true,
	"--reedit-message": true, "--fixup": true, "--squash": true, "--template": true, "--cleanup": true,
	"--trailer": true,
}

// commitArgs reads the options of one `git commit`. Paths given to commit
// (git commit -m x file.go) are committed from the working tree, not the
// index, so they are scanned like paths given to `git add`.
func (c *Commit) commitArgs(args []word) {
	for i := 0; i < len(args); i++ {
		a := args[i].text
		switch {
		case a == "--":
			for _, p := range args[i+1:] {
				c.addPath(p)
			}
			return
		case a == "--all":
			c.All = true
		case a == "--pathspec-from-file" || strings.HasPrefix(a, "--pathspec-from-file="):
			c.AddAll = true
			if a == "--pathspec-from-file" {
				i++
			}
		case commitValueFlags[a]:
			i++
		case strings.HasPrefix(a, "--"):
		case strings.HasPrefix(a, "-") && len(a) > 1:
			// A short cluster such as -am: flags up to the first one that
			// takes a value (the rest of the word, or the next word).
			for j, r := range a[1:] {
				if r == 'a' {
					c.All = true
				}
				if strings.ContainsRune("mFCct", r) {
					if j == len(a)-2 {
						i++
					}
					break
				}
			}
		default:
			c.addPath(args[i])
		}
	}
}

// word is one shell word with its quotes removed.
type word struct {
	text   string
	quoted bool // any part was quoted or escaped
}

// shellCommands splits a command line into simple commands, each a list of
// words. Separators (; & | newline and grouping characters) count only
// outside quotes. An unterminated quote runs to the end of the input.
func shellCommands(cmd string) [][]word {
	var (
		out    [][]word
		cur    []word
		b      strings.Builder
		inWord bool
		quoted bool
		quote  rune // the open quote, or 0
	)
	endWord := func() {
		if inWord {
			cur = append(cur, word{text: b.String(), quoted: quoted})
		}
		b.Reset()
		inWord, quoted = false, false
	}
	endCommand := func() {
		endWord()
		if len(cur) > 0 {
			out = append(out, cur)
		}
		cur = nil
	}
	escaped := false
	for _, r := range cmd {
		switch {
		case escaped:
			escaped = false
			if r != '\n' { // backslash-newline joins lines
				b.WriteRune(r)
			}
		case quote == '\'':
			if r == '\'' {
				quote = 0
			} else {
				b.WriteRune(r)
			}
		case r == '\\':
			escaped, inWord, quoted = true, true, true
		case quote == '"':
			if r == '"' {
				quote = 0
			} else {
				b.WriteRune(r)
			}
		case r == '\'' || r == '"':
			quote, inWord, quoted = r, true, true
		case r == ';' || r == '&' || r == '|' || r == '\n' || r == '(' || r == ')' || r == '{' || r == '}' || r == '`':
			endCommand()
		case r == ' ' || r == '\t' || r == '\r':
			endWord()
		default:
			inWord = true
			b.WriteRune(r)
		}
	}
	endCommand()
	return out
}

// scripts returns the shell scripts a command passes on: the word after a
// -c style flag (sh -c, bash -lc), and the arguments of eval.
func scripts(words []word) []string {
	var out []string
	for i, w := range words {
		// A command substitution runs even inside double quotes:
		// echo "$(git add . && git commit -m x)". The word is read again as
		// a script, where ( ) and backticks split commands.
		if strings.Contains(w.text, "$(") || strings.Contains(w.text, "`") {
			out = append(out, w.text)
		}
		if i > 0 && words[i-1].text == "eval" {
			out = append(out, w.text)
			continue
		}
		if p := words[max(i-1, 0)]; i > 0 && !p.quoted && strings.HasPrefix(p.text, "-") && !strings.HasPrefix(p.text, "--") && strings.HasSuffix(p.text, "c") {
			out = append(out, w.text)
		}
	}
	return out
}

// shellKeywords may stand before a command: `then git commit`, `! git commit`.
var shellKeywords = map[string]bool{
	"if": true, "then": true, "elif": true, "else": true, "do": true, "while": true, "until": true, "!": true,
}

// wrappers run the command given as their arguments.
var wrappers = map[string]bool{
	"command": true, "exec": true, "env": true, "builtin": true, "sudo": true, "doas": true, "time": true,
	"nohup": true, "nice": true, "ionice": true, "timeout": true, "xargs": true, "stdbuf": true, "setsid": true,
	"caffeinate": true, "chronic": true, "watch": true, "eval": true,
}

// gitSubcommand returns the git subcommand of a simple command and its
// arguments, skipping env assignments, shell keywords, wrappers such as
// sudo, and git's global options. Aliases defined on the command line
// (git -c alias.ci='commit -a' ci) are resolved, also through other
// aliases; a shell alias (alias.x='!git commit') is returned as script for
// the caller to parse.
func gitSubcommand(f []word) (sub string, args []word, script string) {
	i := 0
	wrapped := false
	for ; i < len(f); i++ {
		t := f[i].text
		isGit := filepath.Base(t) == "git"
		switch {
		case isGit:
		case strings.Contains(t, "=") && !strings.HasPrefix(t, "-"): // FOO=bar git commit
			continue
		case shellKeywords[t]:
			continue
		case wrappers[filepath.Base(t)]:
			wrapped = true
			continue
		case wrapped: // a wrapper's own options and values: sudo -u bob git
			continue
		}
		break
	}
	if i >= len(f) || filepath.Base(f[i].text) != "git" {
		return "", nil, ""
	}
	return gitArgs(f[i+1:], map[string]alias{}, 0)
}

// alias is a git alias defined on the command line. A --config-env alias
// takes its value from a variable this parser cannot see: unknown.
type alias struct {
	value   string
	unknown bool
}

// maxAliasDepth bounds how many aliases gitArgs follows into each other.
const maxAliasDepth = 4

// gitArgs reads git's arguments after "git": global options, then the
// subcommand. An alias defined with -c or --config-env resolves to what it
// stands for; one that cannot be resolved (its value is unknown, or it
// leads too deep) counts as a commit, erring toward running the checks.
func gitArgs(f []word, aliases map[string]alias, depth int) (string, []word, string) {
	for i := 0; i < len(f); i++ {
		switch a := f[i].text; {
		case a == "-c" && i+1 < len(f):
			i++
			defineAlias(aliases, f[i].text, false)
		case a == "--config-env" && i+1 < len(f):
			i++
			defineAlias(aliases, f[i].text, true)
		case strings.HasPrefix(a, "--config-env="):
			defineAlias(aliases, strings.TrimPrefix(a, "--config-env="), true)
		case a == "-C" || a == "--git-dir" || a == "--work-tree" || a == "--namespace":
			i++ // option with a separate value
		case strings.HasPrefix(a, "-"):
		default:
			al, ok := aliases[strings.ToLower(a)]
			if !ok {
				return a, f[i+1:], ""
			}
			if al.unknown || depth >= maxAliasDepth {
				return "commit", f[i+1:], ""
			}
			if sh, isShell := strings.CutPrefix(strings.TrimSpace(al.value), "!"); isShell {
				return "", nil, sh
			}
			var words []word
			if cmds := shellCommands(al.value); len(cmds) > 0 {
				words = cmds[0]
			}
			if len(words) == 0 {
				return "commit", f[i+1:], ""
			}
			return gitArgs(append(slices.Clip(words), f[i+1:]...), aliases, depth+1)
		}
	}
	return "", nil, ""
}

// defineAlias records an `alias.<name>=<value>` setting. Git alias names are
// case-insensitive, so they are kept in lower case.
func defineAlias(aliases map[string]alias, setting string, fromEnv bool) {
	key, value, found := strings.Cut(setting, "=")
	name, isAlias := strings.CutPrefix(strings.ToLower(key), "alias.")
	if !found || !isAlias || name == "" {
		return
	}
	aliases[name] = alias{value: value, unknown: fromEnv}
}
