package render

import (
	"embed"
	"fmt"
	"path"
	"strings"
	"text/template"

	"github.com/burhon97/senior-kit/cli/internal/pack"
)

//go:embed agents/*.md agents/*.tmpl
var agentFS embed.FS

var agentTemplates = template.Must(template.New("").Option("missingkey=zero").ParseFS(agentFS, "agents/*.md", "agents/*.tmpl"))

// Host is the AI coding tool the built-in agents are for.
type Host struct {
	Name     string // "claude" or "codex"
	Doc      string // the rules file it loads
	Cmd      string // how the user runs a SeniorKit command, before its name
	SkillDir string // where project skills live
	SkillHow string // how an agent loads a skill
}

// Hosts SeniorKit writes agents for.
var (
	Claude = Host{Name: "claude", Doc: "CLAUDE.md", Cmd: "/seniorkit:", SkillDir: ".claude/skills", SkillHow: "with the Skill tool"}
	Codex  = Host{Name: "codex", Doc: "AGENTS.md", Cmd: "$seniorkit-", SkillDir: ".agents/skills", SkillHow: "by reading its `SKILL.md` in `.agents/skills/`"}
)

// AgentPath is where a team member's agent file lives for a host.
func AgentPath(h Host, name string) string {
	if h.Name == Codex.Name {
		return path.Join(".codex/agents", name+".toml")
	}
	return path.Join(".claude/agents", name+".md")
}

var agentTemplate = map[string]string{
	pack.AgentDev:      "dev.md",
	pack.AgentReviewer: "reviewer.md",
	pack.AgentSecurity: "security-reviewer.md",
	pack.AgentTest:     "test-writer.md",
	pack.AgentQA:       "qa-engineer.md",
}

type agentData struct {
	Host     Host
	Name     string
	Kind     string
	Business bool
	Role     string
	Peer     string // the reviewer of a dev agent, the dev agent of a reviewer
	Stack    string
	Dirs     []string
}

// Agents renders SeniorKit's built-in agent for every team member: a
// senior/staff baseline that works offline and follows CLAUDE.md. They are
// the fallback: /seniorkit:skills replaces one with a better agent from the
// web when the user approves, and an agent the user edits or replaces is
// theirs from then on. business reports whether docs/business.md exists.
func Agents(team []Member, h Host, business bool) ([]File, error) {
	peers := map[string]string{}
	for _, m := range team {
		if m.Kind == pack.AgentDev || m.Kind == pack.AgentReviewer {
			peers[m.Side+"/"+m.Kind] = m.Name
		}
	}
	out := make([]File, 0, len(team))
	for _, m := range team {
		d := agentData{Host: h, Name: m.Name, Kind: m.Kind, Business: business, Role: m.Side, Stack: m.Stack, Dirs: m.Dirs}
		switch m.Kind {
		case pack.AgentDev:
			d.Peer = peers[m.Side+"/"+pack.AgentReviewer]
		case pack.AgentReviewer:
			d.Peer = peers[m.Side+"/"+pack.AgentDev]
		}
		var b strings.Builder
		if err := agentTemplates.ExecuteTemplate(&b, agentTemplate[m.Kind], d); err != nil {
			return nil, fmt.Errorf("agent %s: %w", m.Name, err)
		}
		content := []byte(b.String())
		if h.Name == Codex.Name {
			content = codexAgent(b.String())
		}
		out = append(out, File{Path: AgentPath(h, m.Name), Content: content})
	}
	return out, nil
}
