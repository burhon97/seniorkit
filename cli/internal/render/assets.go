package render

import (
	"embed"
	"fmt"
	"path"
	"slices"
	"strings"
	"text/template"

	"github.com/burhon97/senior-kit/cli/internal/model"
)

// File is a whole generated file.
type File struct {
	Path    string // slash path relative to the project root
	Content []byte
}

//go:embed agents/*.md
var agentFS embed.FS

// agentNames lists the generated agents in write order. The budget is three.
var agentNames = []string{"code-reviewer", "security-reviewer", "test-writer"}

var agentTemplates = template.Must(template.New("").Option("missingkey=zero").ParseFS(agentFS, "agents/*.md"))

type agentData struct {
	Stack string
	Rules map[string][]string // section -> rendered rule text
}

// Agents renders the core subagents. They are stack-neutral prompts filled
// with the rules selected for the project, so a project with several packs
// still gets one set of agents.
func Agents(stack string, rules []*model.Rule, d model.Data, workspaces []Workspace) ([]File, error) {
	data := agentData{Stack: stack, Rules: map[string][]string{}}
	var guidance []string
	for _, w := range workspaces {
		cmds, guide, err := commands(w)
		if err != nil {
			return nil, err
		}
		for _, c := range cmds {
			data.Rules[commandSection] = append(data.Rules[commandSection], "In "+w.Title()+": "+c)
		}
		for _, g := range guide {
			if !slices.Contains(guidance, g) {
				guidance = append(guidance, g)
			}
		}
	}
	data.Rules[commandSection] = append(data.Rules[commandSection], guidance...)
	for _, r := range rules {
		if len(workspaces) > 0 && r.Section == commandSection {
			continue
		}
		text, err := r.Render(d)
		if err != nil {
			return nil, err
		}
		if text != "" {
			data.Rules[r.Section] = append(data.Rules[r.Section], text)
		}
	}
	out := make([]File, 0, len(agentNames))
	for _, name := range agentNames {
		var b strings.Builder
		if err := agentTemplates.ExecuteTemplate(&b, name+".md", data); err != nil {
			return nil, fmt.Errorf("agent %s: %w", name, err)
		}
		out = append(out, File{Path: path.Join(".claude/agents", name+".md"), Content: []byte(b.String())})
	}
	return out, nil
}

// Skills maps rendered pack skills to their files.
func Skills(skills []model.Skill) []File {
	out := make([]File, 0, len(skills))
	for _, s := range skills {
		out = append(out, File{Path: path.Join(".claude/skills", s.ID, "SKILL.md"), Content: []byte(s.Body)})
	}
	return out
}

// GitHookPath is where --git-hooks installs the pre-commit hook.
const GitHookPath = ".git/hooks/pre-commit"

// GitHookMarker identifies a pre-commit hook SeniorKit wrote.
const GitHookMarker = "# seniorkit:managed"

// GitHook is the pre-commit script for agents without Claude Code hooks
// (Codex and plain git). It degrades to a warning when seniorkit is missing
// so a fresh clone can still commit.
const GitHook = `#!/bin/sh
` + GitHookMarker + ` (installed by seniorkit init --git-hooks; remove this file to opt out)
if ! command -v seniorkit >/dev/null 2>&1; then
  echo "seniorkit: not installed, skipping pre-commit checks" >&2
  exit 0
fi
exec seniorkit hook git-pre-commit
`
