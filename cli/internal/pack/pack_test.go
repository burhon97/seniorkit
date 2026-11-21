package pack

import (
	"io/fs"
	"slices"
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

// Every bundled fallback skill is declared by its pack, has a SKILL.md whose
// name is its folder, and says where it came from; a third-party one carries
// its license.
func TestBundledSkills(t *testing.T) {
	packs, err := LoadAll(Embedded())
	if err != nil {
		t.Fatal(err)
	}
	total := 0
	for _, p := range packs {
		declared := map[string]bool{}
		for _, s := range p.Skills {
			declared[s.Name] = true
			total++
			files, err := SkillFiles(Embedded(), p.ID, s.Name)
			if err != nil {
				t.Fatal(err)
			}
			has := map[string]string{}
			for _, f := range files {
				has[f.Path] = string(f.Content)
			}
			md := has["SKILL.md"]
			if !strings.Contains(md, "\nname: "+s.Name+"\n") || !strings.Contains(md, "\ndescription:") {
				t.Errorf("%s/%s: SKILL.md needs name: %s and a description", p.ID, s.Name, s.Name)
			}
			if strings.Contains(md, "allowed-tools:") {
				t.Errorf("%s/%s: a bundled skill must not pre-approve tools", p.ID, s.Name)
			}
			if src, ok := has["SOURCE.txt"]; ok && strings.Contains(src, "(MIT)") && has["LICENSE"] == "" {
				t.Errorf("%s/%s: a third-party skill needs its LICENSE", p.ID, s.Name)
			}
			if _, ok := has["SOURCE.txt"]; !ok && !strings.Contains(md, "author: local") {
				t.Errorf("%s/%s: SOURCE.txt is missing", p.ID, s.Name)
			}
		}
		// An agent reads every core SKILL.md each time it starts: keep that
		// under about 25k tokens per agent kind.
		const maxCoreBytes = 100 << 10
		for _, kind := range []string{AgentDev, AgentReviewer, AgentSecurity, AgentTest, AgentQA} {
			size := 0
			for _, s := range p.Skills {
				if slices.Contains(s.Core, kind) {
					data, _ := fs.ReadFile(Embedded(), p.ID+"/"+SkillsDir+"/"+s.Name+"/SKILL.md")
					size += len(data)
				}
			}
			if size > maxCoreBytes {
				t.Errorf("%s: the %s agent preloads %d KB of skills, budget %d KB", p.ID, kind, size>>10, maxCoreBytes>>10)
			}
		}
		entries, _ := fs.ReadDir(Embedded(), p.ID+"/"+SkillsDir)
		for _, e := range entries {
			if !declared[e.Name()] {
				t.Errorf("%s/skills/%s is not declared in pack.yaml", p.ID, e.Name())
			}
		}
	}
	if total == 0 {
		t.Fatal("no bundled skills found")
	}
}
