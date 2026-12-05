package render

import (
	"regexp"
	"strings"

	"go.yaml.in/yaml/v3"
)

// CodexAgent converts a Claude Code agent the user installed (Markdown with
// frontmatter, from `seniorkit agent add`) into a Codex agent file, with
// Claude Code's wording changed to Codex's: AGENTS.md for CLAUDE.md,
// $seniorkit-<name> for /seniorkit:<name>, and skills read from
// .agents/skills/ instead of loaded with the Skill tool.
func CodexAgent(md string) []byte {
	return codexAgentWith(codexWording(md), "# Your agent, installed by `seniorkit agent add`: SeniorKit leaves it alone.\n")
}

var (
	claudeCmdRef = regexp.MustCompile(`/seniorkit:([a-z]+)\b`)
	// codexReplacer changes the host-specific phrases of a Claude Code
	// agent, longest first, so "CLAUDE.md (or AGENTS.md)" does not become
	// "AGENTS.md (or AGENTS.md)".
	codexReplacer = strings.NewReplacer(
		"CLAUDE.md (or AGENTS.md)", Codex.Doc,
		"CLAUDE.md or AGENTS.md", Codex.Doc,
		"CLAUDE.md and AGENTS.md", Codex.Doc,
		Claude.Doc, Codex.Doc,
		Claude.SkillHow, Codex.SkillHow,
		"They are preloaded into your context.", "Read each one's `SKILL.md` in `"+Codex.SkillDir+"/` before you start.",
		Claude.SkillDir, Codex.SkillDir,
	)
)

func codexWording(md string) string {
	return claudeCmdRef.ReplaceAllString(codexReplacer.Replace(md), "$$seniorkit-$1")
}

// codexAgent turns a rendered Claude Code agent (frontmatter and Markdown
// body) into a Codex custom agent: name, description, and the body as
// developer_instructions. Codex agents cannot be limited to some tools, so
// the instructions carry that ("you do not edit files"), and the agent
// inherits the session's sandbox.
func codexAgent(md string) []byte {
	return codexAgentWith(md, "# SeniorKit's built-in agent (`seniorkit update` keeps it current). Edit or replace it and it is yours: SeniorKit leaves it alone.\n")
}

func codexAgentWith(md, header string) []byte {
	front, body := splitFrontmatter(md)
	name, desc := frontmatterFields(front)
	var b strings.Builder
	b.WriteString(header)
	b.WriteString("name = " + tomlString(name) + "\n")
	b.WriteString("description = " + tomlString(desc) + "\n")
	b.WriteString("developer_instructions = " + tomlMultiline(strings.TrimLeft(body, "\n")) + "\n")
	return []byte(b.String())
}

// frontmatterFields reads name and description from YAML frontmatter.
// Frontmatter that is not valid YAML (an unquoted description holding
// ": ") is read line by line, top-level keys only and the first one
// winning, so a line inside a multi-line description such as
// "  name: backend-reviewer" cannot rename the agent.
func frontmatterFields(front string) (name, desc string) {
	var doc struct {
		Name        string `yaml:"name"`
		Description string `yaml:"description"`
	}
	if err := yaml.Unmarshal([]byte(front), &doc); err == nil {
		return strings.TrimSpace(doc.Name), strings.TrimSpace(doc.Description)
	}
	seen := map[string]bool{}
	for line := range strings.SplitSeq(front, "\n") {
		if line == "" || line[0] == ' ' || line[0] == '\t' {
			continue
		}
		k, v, ok := strings.Cut(line, ":")
		if !ok || seen[k] {
			continue
		}
		seen[k] = true
		switch k {
		case "name":
			name = strings.TrimSpace(v)
		case "description":
			desc = strings.TrimSpace(v)
		}
	}
	return name, desc
}

// splitFrontmatter returns the YAML frontmatter and the rest of md.
func splitFrontmatter(md string) (front, body string) {
	rest, ok := strings.CutPrefix(md, "---\n")
	if !ok {
		return "", md
	}
	front, body, ok = strings.Cut(rest, "\n---\n")
	if !ok {
		return "", md
	}
	return front, body
}

// tomlString quotes s as a TOML basic string.
func tomlString(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\n':
			b.WriteString(`\n`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if r < 0x20 || r == 0x7f {
				continue
			}
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// tomlMultiline quotes s as a TOML multi-line basic string.
func tomlMultiline(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"""`, `""\"`)
	if strings.HasSuffix(s, `"`) {
		s += "\n"
	}
	return `"""` + "\n" + s + `"""`
}
