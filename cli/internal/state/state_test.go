package state

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/burhon97/senior-kit/cli/internal/detect"
)

func TestRoundTrip(t *testing.T) {
	root := t.TempDir()
	empty, err := Load(root)
	if err != nil || len(empty.Files) != 0 {
		t.Fatalf("missing state: %+v %v", empty, err)
	}
	s := &State{
		SchemaVersion: SchemaVersion,
		ToolVersion:   "v0.1.0",
		Packs:         []detect.PackRef{{ID: "go", Version: "0.1.0"}},
		Facets:        detect.Facets{"router": {"chi"}},
		Files:         map[string]FileInfo{"CLAUDE.md": {Blocks: []string{"intro", "stack"}}},
	}
	if err := s.Save(root); err != nil {
		t.Fatal(err)
	}
	got, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, s) {
		t.Fatalf("got %+v", got)
	}
}

func TestLoadRejectsUnknownVersionAndGarbage(t *testing.T) {
	for name, body := range map[string]string{
		"future version": `{"schemaVersion": 99}`,
		"garbage":        `{`,
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			p := filepath.Join(root, Path)
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
			if _, err := Load(root); err == nil || !strings.Contains(err.Error(), Path) {
				t.Fatalf("got %v", err)
			}
		})
	}
}

func TestLoadRejectsPathsOutsideProject(t *testing.T) {
	for _, p := range []string{"../x.md", ".claude/agents/../../../x.md", "/etc/passwd", "a/./b", `a\\b`, "", "a//b", "a/"} {
		root := t.TempDir()
		if err := os.MkdirAll(filepath.Join(root, ".seniorkit"), 0o750); err != nil {
			t.Fatal(err)
		}
		data, _ := json.Marshal(map[string]any{"schemaVersion": SchemaVersion, "files": map[string]any{p: map[string]any{"hash": "x"}}})
		if err := os.WriteFile(filepath.Join(root, Path), data, 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(root); err == nil {
			t.Errorf("Load accepted file path %q", p)
		}
	}
}
