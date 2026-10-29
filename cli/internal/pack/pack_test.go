package pack

import (
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"
)

const validPack = `schema: 1
id: demo
version: 1.0.0
name: Demo
detect:
  applies:
    - file_exists: demo.txt
  facets:
    - facet: framework
      value: demo
      any:
        - content_regex: { files: "**/*.txt", pattern: "demo" }
    - facet: script
      any:
        - json_keys: { file: package.json, path: scripts }
rules:
  - id: demo.security.one
    section: security
    level: must
    text: Do the safe thing.
`

func fsWith(t *testing.T, packs map[string]string) fstest.MapFS {
	t.Helper()
	schema, err := fs.ReadFile(Embedded(), schemaPath)
	if err != nil {
		t.Fatal(err)
	}
	m := fstest.MapFS{schemaPath: {Data: schema}}
	for id, body := range packs {
		m[id+"/pack.yaml"] = &fstest.MapFile{Data: []byte(body)}
	}
	return m
}

func TestLoadValid(t *testing.T) {
	packs, err := LoadAll(fsWith(t, map[string]string{"demo": validPack}))
	if err != nil {
		t.Fatalf("LoadAll: %v", err)
	}
	if len(packs) != 1 || packs[0].Rules[0].ID != "demo.security.one" {
		t.Fatalf("unexpected: %+v", packs)
	}
	if packs[0].Detect.Facets[0].Any[0].Compiled == nil {
		t.Fatal("content_regex not compiled")
	}
}

func TestLoadInvalid(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(string) string
		wantErr []string
	}{
		{
			name: "unknown detection rule type",
			mutate: func(s string) string {
				return strings.Replace(s, "file_exists: demo.txt", "file_contains: demo.txt", 1)
			},
			wantErr: []string{"demo/pack.yaml", "/detect/applies/0", "file_contains"},
		},
		{
			name:    "bad rule level",
			mutate:  func(s string) string { return strings.Replace(s, "level: must", "level: always", 1) },
			wantErr: []string{"demo/pack.yaml", "/rules/0/level"},
		},
		{
			name:    "missing required field",
			mutate:  func(s string) string { return strings.Replace(s, "name: Demo\n", "", 1) },
			wantErr: []string{"demo/pack.yaml", "name"},
		},
		{
			name:    "invalid regex",
			mutate:  func(s string) string { return strings.Replace(s, `pattern: "demo"`, `pattern: "(unclosed"`, 1) },
			wantErr: []string{"demo/pack.yaml", "/detect/facets/0/any/0", "content_regex.pattern"},
		},
		{
			name:    "rule id outside pack namespace",
			mutate:  func(s string) string { return strings.Replace(s, "id: demo.security.one", "id: other.security.one", 1) },
			wantErr: []string{"demo/pack.yaml", "/rules/0/id", `must start with "demo."`},
		},
		{
			name:    "facet rule without value",
			mutate:  func(s string) string { return strings.Replace(s, "      value: demo\n", "", 1) },
			wantErr: []string{"demo/pack.yaml", "/detect/facets/0", "value is required"},
		},
		{
			name:    "id does not match directory",
			mutate:  func(s string) string { return strings.Replace(s, "id: demo\n", "id: demox\n", 1) },
			wantErr: []string{"demo/pack.yaml", "/id"},
		},
		{
			name: "duplicate rule id",
			mutate: func(s string) string {
				return s + "  - id: demo.security.one\n    section: security\n    level: must\n    text: Again.\n"
			},
			wantErr: []string{"/rules/1/id", "duplicate"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := tt.mutate(validPack)
			if body == validPack {
				t.Fatal("mutation did not apply")
			}
			_, err := LoadAll(fsWith(t, map[string]string{"demo": body}))
			if err == nil {
				t.Fatal("expected error")
			}
			for _, want := range tt.wantErr {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q does not mention %q", err, want)
				}
			}
		})
	}
}
