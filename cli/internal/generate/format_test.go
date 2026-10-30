package generate

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"go.yaml.in/yaml/v3"
)

const formatsDir = "../../testdata/claude-code"

func compile(t *testing.T, name string) *jsonschema.Schema {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(formatsDir, name))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	c := jsonschema.NewCompiler()
	if err := c.AddResource(name, doc); err != nil {
		t.Fatal(err)
	}
	s, err := c.Compile(name)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// frontmatter returns the YAML header of a Markdown file as a JSON value.
func frontmatter(t *testing.T, p string, data []byte) any {
	t.Helper()
	rest, ok := strings.CutPrefix(string(data), "---\n")
	if !ok {
		t.Fatalf("%s: does not start with frontmatter", p)
	}
	head, _, ok := strings.Cut(rest, "\n---\n")
	if !ok {
		t.Fatalf("%s: frontmatter is not closed", p)
	}
	var v map[string]any
	if err := yaml.Unmarshal([]byte(head), &v); err != nil {
		t.Fatalf("%s: %v", p, err)
	}
	raw, _ := json.Marshal(v)
	out, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// TestGoldenFilesMatchClaudeCodeFormats validates every generated agent,
// skill, and settings file against the pinned Claude Code formats.
func TestGoldenFilesMatchClaudeCodeFormats(t *testing.T) {
	agent, skill, hooks := compile(t, "agent-frontmatter.schema.json"), compile(t, "skill-frontmatter.schema.json"), compile(t, "settings-hooks.schema.json")
	n := 0
	err := filepath.WalkDir(goldenDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(p) //nolint:gosec // test fixture
		if err != nil {
			return err
		}
		slash := filepath.ToSlash(p)
		switch {
		case strings.Contains(slash, "/.claude/agents/"):
			fm := frontmatter(t, p, data)
			if err := agent.Validate(fm); err != nil {
				t.Errorf("%s: %v", p, err)
			}
			if name := fm.(map[string]any)["name"]; name != strings.TrimSuffix(path.Base(slash), ".md") {
				t.Errorf("%s: name %v must match the file name", p, name)
			}
		case strings.Contains(slash, "/.claude/skills/"):
			fm := frontmatter(t, p, data)
			if err := skill.Validate(fm); err != nil {
				t.Errorf("%s: %v", p, err)
			}
			if name := fm.(map[string]any)["name"]; name != path.Base(path.Dir(slash)) {
				t.Errorf("%s: name %v must match the directory name", p, name)
			}
		case strings.HasSuffix(slash, "/.claude/settings.json"):
			v, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
			if err != nil {
				t.Fatalf("%s: %v", p, err)
			}
			if err := hooks.Validate(v); err != nil {
				t.Errorf("%s: %v", p, err)
			}
		default:
			return nil
		}
		n++
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if n < 12 {
		t.Fatalf("validated only %d files", n)
	}
}
