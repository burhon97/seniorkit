package declarative

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/burhon97/senior-kit/cli/internal/audit"
	"github.com/burhon97/senior-kit/cli/internal/detect"
	"github.com/burhon97/senior-kit/cli/internal/pack"
	"github.com/burhon97/senior-kit/cli/internal/scan"
)

// demoPack is a test-only pack: its checks run with no Go code (S3-T3).
const demoPack = `schema: 1
id: demo
version: 0.0.1
name: Demo
detect:
  applies:
    - file_exists: demo.toml
  facets:
    - facet: flavor
      value: spicy
      any:
        - file_exists: spicy.txt
rules: []
checks:
  - id: demo.todo-in-code
    category: quality
    severity: low
    title: TODO left in code
    fix: Resolve it or file an issue.
    regex: { files: ["**/*.src"], pattern: 'TODO', unless: 'ALLOW-TODO' }
  - id: demo.no-readme
    category: quality
    severity: low
    title: No README
    fix: Add one.
    absent_file: ["README*"]
  - id: demo.no-license-header
    category: quality
    severity: low
    confidence: 0.5
    title: No license header anywhere
    fix: Add SPDX headers.
    absent_regex: { files: ["**/*.src"], pattern: 'SPDX-License-Identifier' }
  - id: demo.no-version
    category: quality
    severity: medium
    title: config.json has no version
    fix: Add a version.
    json_path_missing: { file: config.json, path: meta.version }
  - id: demo.left-pad
    category: security
    severity: high
    title: Banned dependency
    fix: Remove it.
    when: 'flavor == "spicy"'
    manifest_dep: { npm: [left-pad], go: [example.com/bad] }
`

func packs(t *testing.T, body string) []*pack.Pack {
	t.Helper()
	schema, err := fs.ReadFile(pack.Embedded(), "schema/pack.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	ps, err := pack.LoadAll(fstest.MapFS{
		"schema/pack.schema.json": {Data: schema},
		"demo/pack.yaml":          {Data: []byte(body)},
	})
	if err != nil {
		t.Fatal(err)
	}
	return ps
}

func project(t *testing.T, files map[string]string, facets detect.Facets) *audit.Input {
	t.Helper()
	root := t.TempDir()
	for p, c := range files {
		full := filepath.Join(root, p)
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(c), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	idx, err := scan.Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	return &audit.Input{Root: root, Index: idx, Packs: []string{"demo"}, Facets: facets}
}

func TestPackDeclaredChecks(t *testing.T) {
	checks, err := FromPacks(packs(t, demoPack))
	if err != nil {
		t.Fatal(err)
	}
	in := project(t, map[string]string{
		"a.src":        "x\n// TODO fix\n",
		"b.src":        "// TODO ALLOW-TODO\n",
		"c.test.src":   "// TODO in a test\n",
		"config.json":  `{"meta": {}}`,
		"package.json": `{"dependencies": {"left-pad": "1.3.0"}}`,
		"go.mod":       "module x\n\ngo 1.27\n\nrequire example.com/bad/v2 v2.0.0\n",
	}, detect.Facets{"flavor": {"spicy"}})

	res, err := audit.Run(context.Background(), in, checks, 2)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, f := range res.Findings {
		got = append(got, f.CheckID+" "+f.File)
	}
	want := "demo.left-pad go.mod|demo.left-pad package.json|demo.no-version config.json|demo.no-license-header |demo.no-readme |demo.todo-in-code a.src"
	if s := strings.Join(got, "|"); s != want {
		t.Fatalf("findings:\n%s\nwant:\n%s", s, want)
	}
	if res.Findings[0].Line != 5 || res.Findings[5].Line != 2 || res.Findings[3].Confidence != 0.5 {
		t.Fatalf("lines or confidence wrong: %+v", res.Findings)
	}

	// The when condition gates the check; a clean project has no findings.
	clean := project(t, map[string]string{"README.md": "x", "a.src": "// SPDX-License-Identifier: MIT\n", "config.json": `{"meta": {"version": 1}}`,
		"package.json": `{"dependencies": {"left-pad": "1.3.0"}}`}, detect.Facets{})
	res, err = audit.Run(context.Background(), clean, checks, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Findings) != 0 {
		t.Fatalf("clean project: %+v", res.Findings)
	}
}

func TestFromPacksRejects(t *testing.T) {
	for name, edit := range map[string][2]string{
		"unknown facet": {`when: 'flavor == "spicy"'`, `when: 'colour == "red"'`},
		"bad regex":     {`pattern: 'TODO'`, `pattern: '('`},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := FromPacks(packs(t, strings.Replace(demoPack, edit[0], edit[1], 1))); err == nil {
				t.Fatal("accepted")
			}
		})
	}
}

func TestPackLoaderRejectsTwoDetectors(t *testing.T) {
	body := strings.Replace(demoPack, `    absent_file: ["README*"]`, "    absent_file: [\"README*\"]\n    json_path_missing: { file: a.json, path: x }", 1)
	schema, _ := fs.ReadFile(pack.Embedded(), "schema/pack.schema.json")
	_, err := pack.LoadAll(fstest.MapFS{"schema/pack.schema.json": {Data: schema}, "demo/pack.yaml": {Data: []byte(body)}})
	if err == nil || !strings.Contains(err.Error(), "exactly one detector") {
		t.Fatalf("got %v", err)
	}
}

func TestEmbeddedPackChecksCompile(t *testing.T) {
	ps, err := pack.LoadAll(pack.Embedded())
	if err != nil {
		t.Fatal(err)
	}
	cs, err := FromPacks(ps)
	if err != nil || len(cs) < 10 {
		t.Fatalf("%d checks, %v", len(cs), err)
	}
}

func TestManifestChecksRunPerWorkspace(t *testing.T) {
	checks, err := FromPacks(packs(t, demoPack))
	if err != nil {
		t.Fatal(err)
	}
	in := project(t, map[string]string{
		"README.md":      "shared by every package",
		"a/config.json":  `{"meta": {}}`,
		"a/package.json": `{"dependencies": {"left-pad": "1.3.0"}}`,
		"b/config.json":  `{"meta": {}}`,
		"b/go.mod":       "module b\n\nrequire example.com/bad v1.0.0\n", // b is not spicy: left-pad's when gates it out
		"a/x.src":        "// SPDX-License-Identifier: MIT\n",
	}, detect.Facets{"flavor": {"spicy"}})
	in.Workspaces = []detect.Workspace{
		{Dir: "a", Packs: []string{"demo"}, Facets: detect.Facets{"flavor": {"spicy"}}},
		{Dir: "b", Packs: []string{"demo"}, Facets: detect.Facets{}},
	}
	res, err := audit.Run(context.Background(), in, checks, 2)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, f := range res.Findings {
		got = append(got, f.CheckID+" "+f.File+":"+strconv.Itoa(f.Line))
	}
	// The root README satisfies absent_file in every package, absent_regex looks only
	// inside each package, and findings name the workspace's files.
	want := "demo.left-pad a/package.json:1|demo.no-version a/config.json:0|demo.no-version b/config.json:0|demo.no-license-header b:0"
	if s := strings.Join(got, "|"); s != want {
		t.Fatalf("findings:\n%s\nwant:\n%s", s, want)
	}
}

const pyPack = `schema: 1
id: demo
version: 0.0.1
name: Demo
detect:
  applies:
    - file_exists: pyproject.toml
  facets: []
rules: []
checks:
  - id: demo.eval
    category: security
    severity: high
    title: eval
    fix: Remove it.
    regex: { files: ["**/*.py"], pattern: 'eval\(', ignore_comments: true }
  - id: demo.bad-dep
    category: security
    severity: high
    title: Banned dependency
    fix: Remove it.
    manifest_dep: { python: [PyCrypto] }
`

func TestPythonChecks(t *testing.T) {
	checks, err := FromPacks(packs(t, pyPack))
	if err != nil {
		t.Fatal(err)
	}
	in := project(t, map[string]string{
		"a.py":             "# eval(x) was here\n    # eval(y)\nresult = eval(z)\n",
		"pyproject.toml":   "[project]\nname = \"x\"\n",
		"requirements.txt": "flask==3.0\npycrypto==2.6.1\n",
	}, detect.Facets{})
	res, err := audit.Run(context.Background(), in, checks, 2)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, f := range res.Findings {
		got = append(got, fmt.Sprintf("%s %s:%d %s", f.CheckID, f.File, f.Line, f.Message))
	}
	want := "demo.bad-dep requirements.txt:2 Banned dependency: pycrypto|demo.eval a.py:3 eval"
	if s := strings.Join(got, "|"); s != want {
		t.Fatalf("findings:\n%s\nwant:\n%s", s, want)
	}
}
