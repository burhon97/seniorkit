// Package codexskills turns SeniorKit's Claude Code commands (plugin/commands)
// into Codex skills, so a Codex user runs `$seniorkit-init` where a Claude
// Code user runs `/seniorkit:init`. The commands stay the single source:
// source/ is a copy of them, kept current by `go test ./internal/codexskills
// -update`, and the Codex wording is applied here.
package codexskills

import (
	"embed"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
)

//go:embed source/*.md
var sourceFS embed.FS

// Marker identifies a skill SeniorKit installed, so setup only ever
// replaces its own files.
const Marker = "<!-- seniorkit:managed (installed by `seniorkit setup`; it is replaced on upgrade) -->"

// Prefix starts every SeniorKit skill name.
const Prefix = "seniorkit-"

// Skill is one installed skill file.
type Skill struct {
	Name    string // e.g. seniorkit-init
	Path    string // relative to the skills folder: <name>/SKILL.md
	Content []byte
}

// All returns every SeniorKit command as a Codex skill, plus the conventions
// skill, sorted by name.
func All() ([]Skill, error) {
	entries, err := sourceFS.ReadDir("source")
	if err != nil {
		return nil, err
	}
	var out []Skill
	for _, e := range entries {
		data, err := sourceFS.ReadFile(path.Join("source", e.Name()))
		if err != nil {
			return nil, err
		}
		cmd := strings.TrimSuffix(e.Name(), ".md")
		var s Skill
		if cmd == "_conventions" {
			s, err = conventions(string(data))
		} else {
			s, err = command(cmd, string(data))
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", e.Name(), err)
		}
		out = append(out, s)
	}
	slices.SortFunc(out, func(a, b Skill) int { return strings.Compare(a.Name, b.Name) })
	return out, nil
}

// codexNote maps what the Claude Code wording means in Codex.
const codexNote = `> **In Codex.** These steps were written for Claude Code; in Codex:
> - **CLAUDE.md** means AGENTS.md, the rules file Codex loads. Keep CLAUDE.md in step only when the project also has it.
> - **AskUserQuestion** means: ask in your reply, with numbered options and the recommended one first, then stop and wait for the answer.
> - **The Skill tool** and a **` + "`seniorkit:<name>`" + ` skill** mean: follow the ` + "`seniorkit-<name>`" + ` skill.
> - **The Agent tool** and **subagents** mean: spawn the named agent from ` + "`.codex/agents/`" + ` and give it the brief.
> - **` + "`.claude/agents/`" + `**, **` + "`.claude/skills/`" + `**, and **` + "`.claude/settings.json`" + `** mean ` + "`.codex/agents/`" + ` (TOML files), ` + "`.agents/skills/`" + `, and ` + "`.codex/hooks.json`" + `. Codex reads the project's ` + "`.codex/`" + ` folder only when the project itself is trusted (Codex asks when it opens a new folder), and runs its hooks once the user also trusts them with ` + "`/hooks`" + `; ` + "`seniorkit doctor`" + ` reports both.
> - **Models** ` + "`haiku`" + `, ` + "`sonnet`" + `, and ` + "`opus`" + ` mean the reasoning effort ` + "`low`" + `, ` + "`medium`" + `, and ` + "`high`" + ` for the spawned agent; report the effort you used where the steps say model.
> - **WebSearch** and **WebFetch** mean your web search.
> - **` + "`$ARGUMENTS`" + `** is what the user typed after the skill name.
> - Run ` + "`seniorkit`" + ` commands as written: SeniorKit detects that it runs in Codex and writes the Codex files.
> - **Codex's sandbox** keeps ` + "`.git/`" + `, ` + "`.codex/`" + `, and ` + "`.agents/`" + ` read-only and blocks the network, even in a trusted project. Run every command that writes there (` + "`seniorkit init --yes`" + `, ` + "`seniorkit update --yes`" + `, ` + "`seniorkit skill add`" + `, ` + "`seniorkit agent add`" + `, ` + "`git init`" + `, ` + "`git commit`" + `) and every command that needs the network (` + "`git ls-remote`" + `, ` + "`git clone`" + `, ` + "`curl`" + `, ` + "`npx`" + `, ` + "`npm install`" + `) with escalated permissions from the first try, so Codex asks the user to approve it. If the user denies it, or the session cannot ask (approvals off, as in ` + "`codex exec`" + `), stop and say what is not set up; for ` + "`seniorkit init --yes`" + ` or ` + "`seniorkit update --yes`" + `, give the user the same command with ` + "`--agent codex`" + ` added (` + "`--agent both`" + ` when the project is also set up for Claude Code) to run in a terminal in the project folder, since without ` + "`--agent`" + ` a terminal sets up every AI tool installed. ` + "`seniorkit config set audience`" + ` writes the user's config outside the project: run it with escalated permissions too, and if that is denied or the session cannot ask, run it again with ` + "`--local`" + `, which saves it in the project's git-ignored ` + "`.seniorkit/local.yaml`" + `. Never work around the sandbox: never apply SeniorKit in a copy of the project, write a git bundle, copy generated files in by hand, or install from a stale cache.
`

// commandRef matches /seniorkit:<name> and `seniorkit:<name>` (a command
// loaded as a skill), but not other seniorkit: words such as the
// seniorkit:allow-secret comment or the seniorkit:begin markers.
var commandRef = regexp.MustCompile("(/|`)seniorkit:([a-z]+)\\b([^-]|$)")

// codexWords rewrites command references into the Codex form, for the
// commands that exist.
func codexWords(s string) string {
	return commandRef.ReplaceAllStringFunc(s, func(m string) string {
		sub := commandRef.FindStringSubmatch(m)
		if !commands[sub[2]] {
			return m
		}
		lead := "$"
		if sub[1] == "`" {
			lead = "`"
		}
		return lead + Prefix + sub[2] + sub[3]
	})
}

// commands are the SeniorKit command names, from source/.
var commands = func() map[string]bool {
	out := map[string]bool{}
	entries, _ := sourceFS.ReadDir("source")
	for _, e := range entries {
		if n := strings.TrimSuffix(e.Name(), ".md"); !strings.HasPrefix(n, "_") {
			out[n] = true
		}
	}
	return out
}()

func command(cmd, md string) (Skill, error) {
	front, body, ok := frontmatter(md)
	if !ok {
		return Skill{}, fmt.Errorf("no frontmatter")
	}
	desc := field(front, "description")
	if desc == "" {
		return Skill{}, fmt.Errorf("no description")
	}
	name := Prefix + cmd
	var b strings.Builder
	fmt.Fprintf(&b, "---\nname: %s\ndescription: %s\n---\n%s\n\n", name, yamlString(codexWords(desc)), Marker)
	b.WriteString("# SeniorKit: " + cmd + "\n\n")
	if hint := field(front, "argument-hint"); hint != "" {
		fmt.Fprintf(&b, "Run as `$%s %s`.\n\n", name, strings.Trim(hint, `"`))
	}
	b.WriteString(codexNote)
	if extra := extraNotes[cmd]; extra != "" {
		b.WriteString(extra)
	}
	b.WriteString("\n")
	b.WriteString(strings.TrimLeft(codexWords(body), "\n"))
	return Skill{Name: name, Path: name + "/SKILL.md", Content: []byte(b.String())}, nil
}

// extraNotes add what one command needs in Codex.
var extraNotes = map[string]string{
	"run": "> - **Starting the run** (`seniorkit run --yes`): it starts Codex sessions of its own and keeps the worktrees outside the project, so it must run outside Codex's sandbox. " +
		"Ask the user to approve running that one command without the sandbox; if they prefer, give them the exact command to run in a terminal instead. " +
		"The preview (`seniorkit run --json`) makes one small Codex call too, so it needs the same approval.\n",
}

func conventions(md string) (Skill, error) {
	front, body, ok := frontmatter(md)
	if !ok {
		return Skill{}, fmt.Errorf("no frontmatter")
	}
	name := field(front, "name")
	desc := strings.Replace(field(front, "description"), "and .claude/ files", ".claude/, .codex/, and .agents/ files", 1)
	var b strings.Builder
	fmt.Fprintf(&b, "---\nname: %s\ndescription: %s\n---\n%s\n\n", name, yamlString(codexWords(desc)), Marker)
	b.WriteString(codexNote + "\n")
	b.WriteString(strings.TrimLeft(codexWords(body), "\n"))
	return Skill{Name: name, Path: name + "/SKILL.md", Content: []byte(b.String())}, nil
}

func frontmatter(md string) (front, body string, ok bool) {
	rest, ok := strings.CutPrefix(md, "---\n")
	if !ok {
		return "", "", false
	}
	return strings.Cut(rest, "\n---\n")
}

func field(front, key string) string {
	for line := range strings.SplitSeq(front, "\n") {
		if k, v, ok := strings.Cut(line, ":"); ok && strings.TrimSpace(k) == key {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// yamlString quotes s for a YAML value.
func yamlString(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}
