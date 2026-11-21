package render

import (
	"strings"
)

// CodexAgent converts a Claude Code agent (Markdown with frontmatter) into
// a Codex agent file.
func CodexAgent(md string) []byte { return codexAgent(md) }

// codexAgent turns a rendered Claude Code agent (frontmatter and Markdown
// body) into a Codex custom agent: name, description, and the body as
// developer_instructions. Codex agents cannot be limited to some tools, so
// the instructions carry that ("you do not edit files"), and the agent
// inherits the session's sandbox.
func codexAgent(md string) []byte {
	front, body := splitFrontmatter(md)
	var name, desc string
	for line := range strings.SplitSeq(front, "\n") {
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		switch strings.TrimSpace(k) {
		case "name":
			name = strings.TrimSpace(v)
		case "description":
			desc = strings.TrimSpace(v)
		}
	}
	var b strings.Builder
	b.WriteString("# SeniorKit's built-in agent (`seniorkit update` keeps it current). Edit or replace it and it is yours: SeniorKit leaves it alone.\n")
	b.WriteString("name = " + tomlString(name) + "\n")
	b.WriteString("description = " + tomlString(desc) + "\n")
	b.WriteString("developer_instructions = " + tomlMultiline(strings.TrimLeft(body, "\n")) + "\n")
	return []byte(b.String())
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
