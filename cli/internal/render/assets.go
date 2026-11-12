package render

import (
	"embed"
	"fmt"
	"path"
	"slices"
	"strings"
	"text/template"

	"github.com/burhon97/senior-kit/cli/internal/model"
	"github.com/burhon97/senior-kit/cli/internal/pack"
)

// File is a whole generated file.
type File struct {
	Path    string // slash path relative to the project root
	Content []byte
}

//go:embed agents/*.md agents/*.tmpl
var agentFS embed.FS

var agentTemplates = template.Must(template.New("").Option("missingkey=zero").ParseFS(agentFS, "agents/*.md", "agents/*.tmpl"))

// Side is one side of the project (frontend or backend) with the rules and
// commands its agents follow. In a monorepo it covers the packages that
// provide that side.
type Side struct {
	Role       string // pack.RoleFrontend or pack.RoleBackend
	Stack      string // pack names for this side, e.g. "Go"
	Dirs       []string
	Rules      []*model.Rule
	Data       model.Data
	Workspaces []Workspace
}

// AgentSet is what Agents renders: the detected sides, the whole project
// (for the cross-cutting security and test agents), and the generated skills.
type AgentSet struct {
	Whole  Side // Role is ignored
	Sides  []Side
	Skills []model.Skill
	// Business reports whether BusinessPath exists; agents follow it, or ask
	// the user about business rules when it does not.
	Business bool
}

type agentData struct {
	Name     string
	Kind     string // pack.Agent*
	Business bool
	Role     string // "frontend", "backend", or "" when no side was detected
	Peer     string // the reviewer of a dev agent, the dev agent of a reviewer
	Stack    string
	Dirs     []string
	Rules    map[string][]string // section -> rendered rule text
	Skills   []agentSkill
}

// agentSkill is a generated skill an agent preloads.
type agentSkill struct {
	Name        string
	Description string
}

// Agents renders senior/staff subagents: a developer and a reviewer for each
// detected side (frontend, backend), then a security reviewer, a test
// writer, and a QA engineer for the whole project. Each agent preloads the skills of its role.
// A project with no detected side gets one developer and one code reviewer.
func Agents(set AgentSet) ([]File, error) {
	type job struct {
		tmpl string
		data agentData
	}
	var jobs []job
	sides := set.Sides
	if len(sides) == 0 {
		w := set.Whole
		w.Role = ""
		sides = []Side{w}
	}
	for _, side := range sides {
		dev, rev := side.Role+"-dev", side.Role+"-reviewer"
		if side.Role == "" {
			dev, rev = "developer", "code-reviewer"
		}
		for _, j := range []struct{ tmpl, name, peer, kind string }{
			{"dev.md", dev, rev, pack.AgentDev},
			{"reviewer.md", rev, dev, pack.AgentReviewer},
		} {
			d, err := sideData(side, set.Skills, j.kind)
			if err != nil {
				return nil, err
			}
			d.Name, d.Peer, d.Kind, d.Business = j.name, j.peer, j.kind, set.Business
			jobs = append(jobs, job{j.tmpl, d})
		}
	}
	whole := set.Whole
	whole.Role = ""
	for _, j := range []struct{ name, kind string }{
		{"security-reviewer", pack.AgentSecurity},
		{"test-writer", pack.AgentTest},
		{"qa-engineer", pack.AgentQA},
	} {
		d, err := sideData(whole, set.Skills, j.kind)
		if err != nil {
			return nil, err
		}
		d.Name, d.Kind, d.Business = j.name, j.kind, set.Business
		jobs = append(jobs, job{j.name + ".md", d})
	}

	out := make([]File, 0, len(jobs))
	for _, j := range jobs {
		var b strings.Builder
		if err := agentTemplates.ExecuteTemplate(&b, j.tmpl, j.data); err != nil {
			return nil, fmt.Errorf("agent %s: %w", j.data.Name, err)
		}
		out = append(out, File{Path: path.Join(".claude/agents", j.data.Name+".md"), Content: []byte(b.String())})
	}
	return out, nil
}

// sideData renders a side's rules and picks the skills an agent of the
// given kind preloads: those of its role (any role when side.Role is "").
func sideData(side Side, skills []model.Skill, kind string) (agentData, error) {
	data := agentData{Role: side.Role, Stack: side.Stack, Dirs: side.Dirs, Rules: map[string][]string{}}
	var guidance []string
	for _, w := range side.Workspaces {
		cmds, guide, err := commands(w)
		if err != nil {
			return data, err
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
	for _, r := range side.Rules {
		if len(side.Workspaces) > 0 && r.Section == commandSection {
			continue
		}
		text, err := r.Render(side.Data)
		if err != nil {
			return data, err
		}
		if text != "" {
			data.Rules[r.Section] = append(data.Rules[r.Section], text)
		}
	}
	for _, s := range skills {
		if (side.Role != "" && s.Role != side.Role) || !slices.Contains(s.Agents, kind) {
			continue
		}
		name, desc := skillMeta(s)
		data.Skills = append(data.Skills, agentSkill{Name: name, Description: desc})
	}
	return data, nil
}

// skillMeta reads name and description from a skill's frontmatter, falling
// back to the skill ID when the frontmatter lacks a name.
func skillMeta(s model.Skill) (name, desc string) {
	name = s.ID
	body, ok := strings.CutPrefix(s.Body, "---\n")
	if !ok {
		return name, desc
	}
	front, _, _ := strings.Cut(body, "\n---")
	for line := range strings.SplitSeq(front, "\n") {
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		v = strings.Trim(strings.TrimSpace(v), `"'`)
		switch strings.TrimSpace(k) {
		case "name":
			if v != "" {
				name = v
			}
		case "description":
			desc = v
		}
	}
	return name, desc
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
