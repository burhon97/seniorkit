package generate

import (
	"flag"
	"io/fs"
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

// Budgets (SC5): CLAUDE.md/AGENTS.md at most 150 lines (S1-T8 targets 120
// for the clean fixtures); agents of 150 lines each (an agent loads only when
// it runs, so it can carry a senior engineer's full rule set, unlike
// CLAUDE.md, which every session loads). Agents: a dev and a reviewer per
// side (frontend, backend) plus security, test, and QA (only for an app that
// runs), so at most 7.
// Skills: up to 14 per pack (7 per role), and a fixture holds at most two packs.
const (
	maxAgents     = 7
	maxSkills     = 24
	maxAssetLines = 150
)

// TestGolden renders every fixture and compares each planned file with its
// golden copy. Run `go test ./internal/generate -update` to refresh them.
func TestGolden(t *testing.T) {
	entries, err := os.ReadDir(fixturesDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		// The -vuln fixtures exist for the audit benchmark and carry their own AI config.
		if !e.IsDir() || strings.HasSuffix(e.Name(), "-vuln") {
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
			agents, skills := 0, 0
			planned := map[string]bool{}
			for _, f := range plan.Files {
				planned[f.Path] = true
				if f.Status != StatusCreate {
					t.Errorf("%s: status %s, want create (fixtures have no AI config)", f.Path, f.Status)
				}
				budget := maxLines
				switch {
				case strings.HasPrefix(f.Path, ".claude/agents/"):
					agents++
					budget = maxAssetLines
				case strings.HasPrefix(f.Path, ".claude/skills/"):
					skills++
					budget = maxAssetLines
				}
				if n := LineCount(f.After); n > budget {
					t.Errorf("%s: %d lines exceeds budget %d", f.Path, n, budget)
				}
				golden := filepath.Join(goldenDir, e.Name(), filepath.FromSlash(f.Path))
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
			// A golden file the plan no longer produces (an agent or skill
			// SeniorKit stopped generating) is stale: -update deletes it.
			fixtureGolden := filepath.Join(goldenDir, e.Name())
			err = filepath.WalkDir(fixtureGolden, func(p string, d fs.DirEntry, err error) error {
				if err != nil || d.IsDir() {
					return err
				}
				rel, err := filepath.Rel(fixtureGolden, p)
				if err != nil || planned[filepath.ToSlash(rel)] {
					return err
				}
				if *update {
					return os.Remove(p)
				}
				t.Errorf("%s is no longer generated (run with -update to delete it)", p)
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if agents > maxAgents || skills > maxSkills {
				t.Errorf("%d agents and %d skills exceed the budget of %d and %d", agents, skills, maxAgents, maxSkills)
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
