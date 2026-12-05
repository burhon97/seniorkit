package render

import (
	"strings"
	"testing"
)

func TestAgents(t *testing.T) {
	team := Team(Side{Stack: "Go (chi)"}, []Side{{Role: "backend", Stack: "Go (chi)", Dirs: []string{"api"}}}, true)
	files, err := Agents(team, Claude, true, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != len(team) {
		t.Fatalf("%d agents for %d members", len(files), len(team))
	}
	byPath := map[string]string{}
	for _, f := range files {
		byPath[f.Path] = string(f.Content)
	}
	dev := byPath[".claude/agents/backend-dev.md"]
	for _, want := range []string{"name: backend-dev\n", "hands off to backend-reviewer", "`api/`", "Go (chi)", "CLAUDE.md is already in your context", "lists for `backend-dev`", "`docs/business.md`", "Never commit, push", "20 to 25 years", "### Data", "### Concurrency and distributed work", "Priorities when they conflict"} {
		if !strings.Contains(dev, want) {
			t.Errorf("backend-dev lacks %q", want)
		}
	}
	if !strings.Contains(byPath[".claude/agents/backend-reviewer.md"], "after backend-dev finishes") {
		t.Error("reviewer does not name its dev")
	}
	for _, want := range []string{"after backend-dev finishes", "**Confirmed**", "| Sev | Status | Location |", "### Data", "changes required (what backend-dev must fix"} {
		if !strings.Contains(byPath[".claude/agents/backend-reviewer.md"], want) {
			t.Errorf("backend-reviewer lacks %q", want)
		}
	}
	if strings.Contains(byPath[".claude/agents/backend-dev.md"], "### Rendering performance") {
		t.Error("backend-dev got frontend rules")
	}
	if _, ok := byPath[".claude/agents/qa-engineer.md"]; !ok {
		t.Error("no qa-engineer")
	}
	for p, c := range byPath {
		// Built-in skills are gone: agents must not name one.
		for _, old := range []string{"senior-engineering", "stack-discovery", "root-cause-debugging", "design-decisions", "code-review-standard", "Extra skills"} {
			if strings.Contains(c, old) {
				t.Errorf("%s still names %q", p, old)
			}
		}
		if strings.Contains(c, "<no value>") {
			t.Errorf("%s has a missing template value", p)
		}
	}

	general, err := Agents(Team(Side{Stack: "Bash"}, nil, false), Claude, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if c := string(general[0].Content); !strings.Contains(c, "hands off to code-reviewer") || !strings.Contains(c, "There is no `docs/business.md` yet") {
		t.Errorf("general developer:\n%s", c)
	}
}

func TestCodexAgents(t *testing.T) {
	team := Team(Side{Stack: "Go"}, []Side{{Role: "backend", Stack: "Go"}}, true)
	files, err := Agents(team, Codex, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 5 {
		t.Fatalf("%d agents", len(files))
	}
	for _, f := range files {
		c := string(f.Content)
		if !strings.HasPrefix(f.Path, ".codex/agents/") || !strings.HasSuffix(f.Path, ".toml") {
			t.Errorf("path %s", f.Path)
		}
		for _, want := range []string{"\nname = \"", "\ndescription = \"", "\ndeveloper_instructions = \"\"\"\n", "AGENTS.md is already in your context", "$seniorkit-business"} {
			if !strings.Contains(c, want) {
				t.Errorf("%s lacks %q", f.Path, want)
			}
		}
		if strings.Contains(c, "\ntools:") {
			t.Errorf("%s keeps the Claude frontmatter", f.Path)
		}
	}
}

func TestTomlMultiline(t *testing.T) {
	got := tomlMultiline(`a \ b """ c"`)
	if got != "\"\"\"\na \\\\ b \"\"\\\" c\"\n\"\"\"" {
		t.Errorf("got %q", got)
	}
}

// An agent installed with `seniorkit agent add` is written for Codex from
// its Claude Code version: converting each built-in Claude Code agent must
// give the Codex agent SeniorKit renders itself, apart from the header.
func TestCodexAgentWording(t *testing.T) {
	team := Team(Side{Stack: "Go (chi)"}, []Side{{Role: "backend", Stack: "Go (chi)"}}, true)
	for _, business := range []bool{false, true} {
		for _, skills := range []map[string]AgentSkills{nil, {"backend-dev": {Core: []string{"go-style"}, OnDemand: []string{"go-grpc"}}}} {
			claude, err := Agents(team, Claude, business, skills)
			if err != nil {
				t.Fatal(err)
			}
			codex, err := Agents(team, Codex, business, skills)
			if err != nil {
				t.Fatal(err)
			}
			for i := range claude {
				_, got, _ := strings.Cut(string(CodexAgent(string(claude[i].Content))), "\n")
				_, want, _ := strings.Cut(string(codex[i].Content), "\n")
				if got != want {
					t.Errorf("%s (business %v, skills %v): converted agent differs from the Codex one\n--- got\n%s\n--- want\n%s", team[i].Name, business, skills != nil, got, want)
				}
			}
		}
	}
	if got := string(CodexAgent("---\nname: x\ndescription: d\n---\nRead CLAUDE.md (or AGENTS.md) and suggest /seniorkit:plan.\n")); !strings.Contains(got, "Read AGENTS.md and suggest $seniorkit-plan.") || !strings.HasPrefix(got, "# Your agent") {
		t.Fatalf("converted:\n%s", got)
	}
}

// A line inside a multi-line description cannot rename the agent: an agent
// installed as one member must not claim another member's name in Codex.
func TestCodexAgentNameComesFromTheNameKey(t *testing.T) {
	for label, front := range map[string]string{
		"block description": "name: docs-writer\ndescription: |\n  Writes docs.\n  name: backend-reviewer\n",
		"invalid yaml":      "name: docs-writer\ndescription: Writes docs: guides\n  name: backend-reviewer\n",
	} {
		got := string(CodexAgent("---\n" + front + "---\n\nBody.\n"))
		if !strings.Contains(got, "\nname = \"docs-writer\"\n") {
			t.Errorf("%s: name taken from the description:\n%s", label, got)
		}
	}
	got := string(CodexAgent("---\nname: \"docs-writer\"\ndescription: \"Writes docs\"\n---\n\nBody.\n"))
	if !strings.Contains(got, "\nname = \"docs-writer\"\ndescription = \"Writes docs\"\n") {
		t.Errorf("quoted values kept their quotes:\n%s", got)
	}
}
