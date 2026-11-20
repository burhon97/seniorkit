package render

import (
	"strings"
	"testing"

	"github.com/burhon97/senior-kit/cli/internal/model"
)

func TestCodexAgents(t *testing.T) {
	skills := []model.Skill{
		{ID: "go-testing", Role: "backend", Agents: []string{"dev", "test"}, Body: "---\nname: go-testing\ndescription: Tests.\n---\nbody"},
		{Pack: "go", ID: "go-api-qa", Role: "backend", Agents: []string{"qa"}, Body: "---\nname: go-api-qa\ndescription: QA.\n---\nbody"},
	}
	files, err := Agents(AgentSet{Whole: Side{Stack: "Go"}, Sides: []Side{{Role: "backend", Stack: "Go"}}, Skills: skills}, Codex)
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
		for _, want := range []string{"\nname = \"", "\ndescription = \"", "\ndeveloper_instructions = \"\"\"\n", "AGENTS.md is already in your context"} {
			if !strings.Contains(c, want) {
				t.Errorf("%s lacks %q", f.Path, want)
			}
		}
		for _, bad := range []string{"CLAUDE.md", "Skill tool", "/seniorkit:", "\ntools:"} {
			if strings.Contains(c, bad) {
				t.Errorf("%s has Claude Code wording %q", f.Path, bad)
			}
		}
		if !strings.HasSuffix(c, "\"\"\"\n") {
			t.Errorf("%s: unterminated instructions", f.Path)
		}
	}
	dev := string(files[0].Content)
	if !strings.Contains(dev, "`$seniorkit-business`") || !strings.Contains(dev, "by reading its `SKILL.md` in `.agents/skills/`") {
		t.Errorf("dev wording:\n%s", dev)
	}
	if got := Skills(skills, Codex); got[0].Path != ".agents/skills/go-testing/SKILL.md" {
		t.Errorf("skill path %s", got[0].Path)
	}
}

func TestTOMLStrings(t *testing.T) {
	if got := tomlString("a \"b\" \\ c\nd"); got != `"a \"b\" \\ c\nd"` {
		t.Errorf("basic: %s", got)
	}
	got := tomlMultiline("run `x` with \\n and \"\"\" inside, ends with \"")
	if strings.Count(got, `"""`) != 2 || !strings.Contains(got, `\\n`) || !strings.Contains(got, `""\"`) || !strings.HasSuffix(got, "\"\n\"\"\"") {
		t.Errorf("multiline: %s", got)
	}
}
