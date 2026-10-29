package generate

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite golden files")

const (
	fixturesDir = "../../../testdata/fixtures"
	goldenDir   = "../../testdata/golden"
	// SC5 budget is 150 lines per file; S1-T8 targets 120 for clean fixtures.
	maxLines = 120
)

// TestGolden renders every fixture and compares CLAUDE.md and AGENTS.md with
// the golden files. Run `go test ./internal/generate -update` to refresh them.
func TestGolden(t *testing.T) {
	entries, err := os.ReadDir(fixturesDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		t.Run(e.Name(), func(t *testing.T) {
			plan, err := Build(filepath.Join(fixturesDir, e.Name()), Options{ToolVersion: "test"})
			if err != nil {
				t.Fatal(err)
			}
			if e.Name() == "empty" {
				if len(plan.Files) != 0 {
					t.Fatalf("empty fixture planned files: %v", plan.Files)
				}
				return
			}
			if len(plan.Files) != 2 {
				t.Fatalf("planned %d files", len(plan.Files))
			}
			for _, f := range plan.Files {
				if f.Status != StatusCreate {
					t.Errorf("%s: status %s, want create (fixtures have no AI config)", f.Path, f.Status)
				}
				if n := LineCount(f.After); n > maxLines {
					t.Errorf("%s: %d lines exceeds budget %d", f.Path, n, maxLines)
				}
				golden := filepath.Join(goldenDir, e.Name(), f.Path)
				if *update {
					if err := os.MkdirAll(filepath.Dir(golden), 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(golden, f.After, 0o644); err != nil {
						t.Fatal(err)
					}
					continue
				}
				want, err := os.ReadFile(golden)
				if err != nil {
					t.Fatalf("%v (run with -update to create)", err)
				}
				if string(want) != string(f.After) {
					t.Errorf("%s differs from %s (run with -update after reviewing):\n%s", f.Path, golden, f.After)
				}
			}
		})
	}
}

// TestTargetsShareRules checks the single-source-of-truth property: apart from
// the intro, CLAUDE.md and AGENTS.md carry the same rule lines.
func TestTargetsShareRules(t *testing.T) {
	plan, err := Build(filepath.Join(fixturesDir, "next-app-clean"), Options{})
	if err != nil {
		t.Fatal(err)
	}
	rules := func(b []byte) string {
		var out []string
		for _, l := range strings.Split(string(b), "\n") {
			if strings.HasPrefix(l, "- ") {
				out = append(out, l)
			}
		}
		return strings.Join(out, "\n")
	}
	if a, b := rules(plan.Files[0].After), rules(plan.Files[1].After); a != b {
		t.Fatalf("CLAUDE.md and AGENTS.md rules diverge:\n%s\n---\n%s", a, b)
	}
}
