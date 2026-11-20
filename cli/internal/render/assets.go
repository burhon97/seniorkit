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

// Side is one side of the project (frontend or backend). In a monorepo it
// covers the packages that provide that side, listed in Dirs.
type Side struct {
	Role  string // one of pack.Roles
	Stack string // detected stack for this side, e.g. "Go (chi)"
	Dirs  []string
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

// Host is the AI coding tool the generated agents and skills are for.
type Host struct {
	Name     string // HostClaude or HostCodex
	Doc      string // the rules file it loads
	Cmd      string // how the user runs a SeniorKit command, before its name
	SkillDir string // where project skills live
	SkillHow string // how an agent loads a skill
}

// Hosts SeniorKit generates for.
var (
	Claude = Host{Name: "claude", Doc: "CLAUDE.md", Cmd: "/seniorkit:", SkillDir: ".claude/skills", SkillHow: "with the Skill tool"}
	Codex  = Host{Name: "codex", Doc: "AGENTS.md", Cmd: "$seniorkit-", SkillDir: ".agents/skills", SkillHow: "by reading its `SKILL.md` in `.agents/skills/`"}
)

type agentData struct {
	Host     Host
	Name     string
	Kind     string // pack.Agent*
	Business bool
	Role     string // one of pack.Roles, or "" when no side was detected
	Peer     string // the reviewer of a dev agent, the dev agent of a reviewer
	Stack    string
	Dirs     []string
	Skills   []agentSkill
}

// agentSkill is a generated skill an agent preloads.
type agentSkill struct {
	Name        string
	Description string
}

// Agents renders senior/staff subagents: a developer and a reviewer for each
// detected side (frontend, backend, mobile, smart-contract), then a security reviewer, a test
// writer, and a QA engineer for the whole project. Each agent preloads the skills of its role.
// The QA engineer tests the running app, so it is generated only when a detected
// pack ships a QA skill that says how to start and exercise it (scripts, schemas,
// and libraries get none).
// A project with no detected side gets one developer and one code reviewer.
//
// For Codex the same agents become .codex/agents/<name>.toml files.
func Agents(set AgentSet, h Host) ([]File, error) {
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
			d := sideData(side, set.Skills, j.kind)
			d.Name, d.Peer, d.Kind, d.Business, d.Host = j.name, j.peer, j.kind, set.Business, h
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
		if j.kind == pack.AgentQA && !runnable(set.Skills) {
			continue
		}
		d := sideData(whole, set.Skills, j.kind)
		d.Name, d.Kind, d.Business, d.Host = j.name, j.kind, set.Business, h
		jobs = append(jobs, job{j.name + ".md", d})
	}

	out := make([]File, 0, len(jobs))
	for _, j := range jobs {
		var b strings.Builder
		if err := agentTemplates.ExecuteTemplate(&b, j.tmpl, j.data); err != nil {
			return nil, fmt.Errorf("agent %s: %w", j.data.Name, err)
		}
		if h.Name == Codex.Name {
			out = append(out, File{Path: path.Join(".codex/agents", j.data.Name+".toml"), Content: codexAgent(b.String())})
			continue
		}
		out = append(out, File{Path: path.Join(".claude/agents", j.data.Name+".md"), Content: []byte(b.String())})
	}
	return out, nil
}

// runnable reports whether a detected pack (not the core layer) ships a skill
// for the QA engineer, which is how SeniorKit knows how to run the app.
func runnable(skills []model.Skill) bool {
	for _, s := range skills {
		if s.Pack != CorePack && slices.Contains(s.Agents, pack.AgentQA) {
			return true
		}
	}
	return false
}

// sideData picks the skills an agent of the given kind loads: those of its
// role (any role when side.Role is ""). Rules and commands are not repeated:
// subagents already have CLAUDE.md in their context.
func sideData(side Side, skills []model.Skill, kind string) agentData {
	data := agentData{Role: side.Role, Stack: side.Stack, Dirs: side.Dirs}
	for _, s := range skills {
		// A skill without a role (from an add-on pack) belongs to every side.
		if (side.Role != "" && s.Role != "" && s.Role != side.Role) || !slices.Contains(s.Agents, kind) {
			continue
		}
		name, desc := skillMeta(s)
		data.Skills = append(data.Skills, agentSkill{Name: name, Description: desc})
	}
	return data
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

// Skills maps rendered pack skills to their files in the host's skill folder.
func Skills(skills []model.Skill, h Host) []File {
	out := make([]File, 0, len(skills))
	for _, s := range skills {
		out = append(out, File{Path: path.Join(h.SkillDir, s.ID, "SKILL.md"), Content: []byte(s.Body)})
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
