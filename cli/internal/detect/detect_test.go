package detect

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"testing"

	"github.com/burhon97/senior-kit/cli/internal/pack"
	"github.com/burhon97/senior-kit/cli/internal/scan"
)

func project(t *testing.T, files map[string]string) *scan.FileIndex {
	t.Helper()
	root := t.TempDir()
	for rel, body := range files {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	idx, err := scan.Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	return idx
}

func facetPack(rules ...pack.FacetRule) *pack.Pack {
	return &pack.Pack{
		ID: "t", Version: "1.0.0",
		Detect: pack.Detect{
			Applies: []pack.Condition{{Glob: "**"}},
			Facets:  rules,
		},
	}
}

func TestConditionTypes(t *testing.T) {
	idx := project(t, map[string]string{
		"package.json":         `{"dependencies":{"next":"15"},"scripts":{"test":"vitest","lint":"eslint ."}}`,
		"go.mod":               "module x\n\ngo 1.27\n\nrequire github.com/jackc/pgx/v5 v5.7.0\n",
		"src/server.ts":        "app.listen(3000)",
		"deploy/fly.toml":      "app='x'",
		"pnpm-lock.yaml":       "lockfileVersion: 9",
		"internal/api/main.go": "mux := http.NewServeMux()",
		"pyproject.toml":       "[project]\nname = \"x\"\ndependencies = [\"Django>=5\"]\n",
	})
	tests := []struct {
		name string
		cond pack.Condition
		want []string // facet values for facet "f"; nil = no match
	}{
		{"file_exists hit", pack.Condition{FileExists: "pnpm-lock.yaml"}, []string{"v"}},
		{"file_exists miss", pack.Condition{FileExists: "yarn.lock"}, nil},
		{"glob hit", pack.Condition{Glob: "**/fly.toml"}, []string{"v"}},
		{"glob miss", pack.Condition{Glob: "**/*.py"}, nil},
		{"gomod_require prefix", pack.Condition{GomodRequire: "github.com/jackc/pgx"}, []string{"v"}},
		{"gomod_require no partial segment", pack.Condition{GomodRequire: "github.com/jackc/pg"}, nil},
		{"py_require any spelling", pack.Condition{PyRequire: "django"}, []string{"v"}},
		{"py_require miss", pack.Condition{PyRequire: "flask"}, nil},
		{"json_path hit", pack.Condition{JSONPath: &pack.JSONRef{File: "package.json", Path: "dependencies.next"}}, []string{"v"}},
		{"json_path miss", pack.Condition{JSONPath: &pack.JSONRef{File: "package.json", Path: "dependencies.react"}}, nil},
		{"json_path through scalar", pack.Condition{JSONPath: &pack.JSONRef{File: "package.json", Path: "dependencies.next.x"}}, nil},
		{"json_path missing file", pack.Condition{JSONPath: &pack.JSONRef{File: "tsconfig.json", Path: "a"}}, nil},
		{"content_regex hit", pack.Condition{ContentRegex: &pack.ContentRegex{Files: "**/*.go", Pattern: `http\.NewServeMux`}, Compiled: regexp.MustCompile(`http\.NewServeMux`)}, []string{"v"}},
		{"content_regex miss", pack.Condition{ContentRegex: &pack.ContentRegex{Files: "**/*.ts", Pattern: "gin"}, Compiled: regexp.MustCompile("gin")}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res, err := Detect(idx, []*pack.Pack{facetPack(pack.FacetRule{Facet: "f", Value: "v", Any: []pack.Condition{tt.cond}})})
			if err != nil {
				t.Fatal(err)
			}
			if got := res.Facets["f"]; !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
		})
	}

	t.Run("json_keys emits one value per key", func(t *testing.T) {
		res, err := Detect(idx, []*pack.Pack{facetPack(pack.FacetRule{Facet: "script", Any: []pack.Condition{{JSONKeys: &pack.JSONRef{File: "package.json", Path: "scripts"}}}})})
		if err != nil {
			t.Fatal(err)
		}
		if got := res.Facets["script"]; !reflect.DeepEqual(got, []string{"lint", "test"}) {
			t.Fatalf("got %v", got)
		}
		if got := res.Evidence["script=test"]; !reflect.DeepEqual(got, []string{"package.json"}) {
			t.Fatalf("evidence %v", got)
		}
	})
}

func TestPackAppliesOnlyWhenConditionMatches(t *testing.T) {
	idx := project(t, map[string]string{"go.mod": "module x\n"})
	ts := &pack.Pack{ID: "typescript", Version: "1.0.0", Detect: pack.Detect{
		Applies: []pack.Condition{{FileExists: "package.json"}},
		Facets:  []pack.FacetRule{{Facet: "language", Value: "typescript", Any: []pack.Condition{{Glob: "**"}}}},
	}}
	g := &pack.Pack{ID: "go", Version: "1.0.0", Detect: pack.Detect{
		Applies: []pack.Condition{{FileExists: "go.mod"}},
		Facets:  []pack.FacetRule{{Facet: "language", Value: "go", Any: []pack.Condition{{FileExists: "go.mod"}}}},
	}}
	res, err := Detect(idx, []*pack.Pack{g, ts})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(res.Packs, []PackRef{{ID: "go", Version: "1.0.0"}}) {
		t.Fatalf("packs %v", res.Packs)
	}
	if !reflect.DeepEqual(res.Facets, Facets{"language": {"go"}}) {
		t.Fatalf("facets %v", res.Facets)
	}
}

func TestMalformedJSONIsAnError(t *testing.T) {
	idx := project(t, map[string]string{"tsconfig.json": "{nope"})
	_, err := Detect(idx, []*pack.Pack{facetPack(pack.FacetRule{Facet: "f", Value: "v", Any: []pack.Condition{{JSONPath: &pack.JSONRef{File: "tsconfig.json", Path: "a"}}}})})
	if err == nil {
		t.Fatal("expected error for malformed JSON")
	}
}

func TestDetectMonorepo(t *testing.T) {
	goPack := &pack.Pack{ID: "go", Version: "1.0.0", Detect: pack.Detect{
		Applies: []pack.Condition{{FileExists: "go.mod"}},
		Facets: []pack.FacetRule{
			{Facet: "router", Value: "chi", Any: []pack.Condition{{GomodRequire: "github.com/go-chi/chi"}}},
			{Facet: "lint", Value: "golangci-lint", Any: []pack.Condition{{ConfigFile: ".golangci.yml"}}},
		},
	}}
	tsPack := &pack.Pack{ID: "typescript", Version: "1.0.0", Detect: pack.Detect{
		Applies: []pack.Condition{{FileExists: "package.json"}},
		Facets: []pack.FacetRule{
			{Facet: "script", Any: []pack.Condition{{JSONKeys: &pack.JSONRef{File: "package.json", Path: "scripts"}}}},
		},
	}}
	idx := project(t, map[string]string{
		"go.work":           "go 1.27\n\nuse ./api\n",
		".golangci.yml":     "version: 2",
		"api/go.mod":        "module api\n\ngo 1.27\n\nrequire github.com/go-chi/chi/v5 v5.2.0\n",
		"web/package.json":  `{"scripts":{"test":"vitest"}}`,
		"docs/package.json": `{}`,
	})
	res, err := Detect(idx, []*pack.Pack{goPack, tsPack})
	if err != nil {
		t.Fatal(err)
	}
	want := []Workspace{
		{Dir: "api", Packs: []string{"go"}, Facets: Facets{"router": {"chi"}, "lint": {"golangci-lint"}}, GoVersion: "1.27"},
		{Dir: "docs", Packs: []string{"typescript"}, Facets: Facets{}},
		{Dir: "web", Packs: []string{"typescript"}, Facets: Facets{"script": {"test"}}},
	}
	if !reflect.DeepEqual(res.Workspaces, want) {
		t.Fatalf("workspaces = %+v\nwant %+v", res.Workspaces, want)
	}
	if !reflect.DeepEqual(res.Packs, []PackRef{{"go", "1.0.0"}, {"typescript", "1.0.0"}}) {
		t.Fatalf("packs = %+v", res.Packs)
	}
	if !reflect.DeepEqual(res.Facets, Facets{"router": {"chi"}, "lint": {"golangci-lint"}, "script": {"test"}}) {
		t.Fatalf("facets = %+v", res.Facets)
	}
	for k, v := range map[string][]string{
		"router=chi":         {"api/go.mod"},
		"lint=golangci-lint": {".golangci.yml"}, // found at the root, reported from there
		"script=test":        {"web/package.json"},
	} {
		if !reflect.DeepEqual(res.Evidence[k], v) {
			t.Errorf("evidence %s = %q, want %q", k, res.Evidence[k], v)
		}
	}
}

func TestDetectRootOnlyIsNotAMonorepo(t *testing.T) {
	p := &pack.Pack{ID: "go", Version: "1.0.0", Detect: pack.Detect{Applies: []pack.Condition{{FileExists: "go.mod"}}}}
	idx := project(t, map[string]string{
		"go.mod":         "module x\n",
		"go.work":        "go 1.27\n\nuse (\n\t.\n\t./tools\n)\n",
		"tools/README":   "no manifest, so not a package",
		"tools/main.txt": "x",
	})
	res, err := Detect(idx, []*pack.Pack{p})
	if err != nil {
		t.Fatal(err)
	}
	if res.Workspaces != nil || len(res.Packs) != 1 {
		t.Fatalf("got %+v, want a single-package result", res)
	}
}
