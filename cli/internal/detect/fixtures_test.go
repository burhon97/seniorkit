package detect

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/burhon97/senior-kit/cli/internal/pack"
	"github.com/burhon97/senior-kit/cli/internal/scan"
)

const fixturesDir = "../../../testdata/fixtures"

// TestFixtureFacets is the SC1 golden test: every fixture's detected facets
// must equal the facets listed in its EXPECTED.yaml.
func TestFixtureFacets(t *testing.T) {
	packs, err := pack.LoadAll(pack.Embedded())
	if err != nil {
		t.Fatalf("load packs: %v", err)
	}
	entries, err := os.ReadDir(fixturesDir)
	if err != nil {
		t.Fatal(err)
	}
	ran := 0
	for _, e := range entries {
		dir := filepath.Join(fixturesDir, e.Name())
		expected := filepath.Join(dir, "EXPECTED.yaml")
		if !e.IsDir() {
			continue
		}
		if _, err := os.Stat(expected); err != nil {
			continue
		}
		ran++
		t.Run(e.Name(), func(t *testing.T) {
			var want struct {
				Facets Facets `yaml:"facets"`
			}
			data, err := os.ReadFile(expected)
			if err != nil {
				t.Fatal(err)
			}
			if err := yaml.Unmarshal(data, &want); err != nil {
				t.Fatalf("parse EXPECTED.yaml: %v", err)
			}
			idx, err := scan.Scan(dir)
			if err != nil {
				t.Fatal(err)
			}
			res, err := Detect(idx, packs)
			if err != nil {
				t.Fatal(err)
			}
			if want.Facets == nil {
				want.Facets = Facets{}
			}
			if !reflect.DeepEqual(res.Facets, want.Facets) {
				for k := range mergeKeys(res.Facets, want.Facets) {
					if !reflect.DeepEqual(res.Facets[k], want.Facets[k]) {
						t.Errorf("facet %s: got %v, want %v (evidence: %v)", k, res.Facets[k], want.Facets[k], evidenceFor(res, k))
					}
				}
			}
		})
	}
	if ran < 4 {
		t.Fatalf("only %d fixtures found under %s", ran, fixturesDir)
	}
}

func mergeKeys(a, b Facets) map[string]bool {
	m := map[string]bool{}
	for k := range a {
		m[k] = true
	}
	for k := range b {
		m[k] = true
	}
	return m
}

func evidenceFor(r *Result, facet string) map[string][]string {
	out := map[string][]string{}
	for _, v := range r.Facets[facet] {
		out[v] = r.Evidence[facet+"="+v]
	}
	return out
}
