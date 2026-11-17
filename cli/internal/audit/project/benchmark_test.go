package project

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"go.yaml.in/yaml/v3"

	"github.com/burhon97/senior-kit/cli/internal/audit"
	"github.com/burhon97/senior-kit/cli/internal/generate"
)

const (
	fixturesDir  = "../../../../testdata/fixtures"
	reportSchema = "../../../../schemas/audit-report.v1.json"
	// SC2: the clean fixtures score at least this after `seniorkit init`.
	minCleanScore = 90
	// SC3: distinct issue types the vulnerable fixtures must exercise.
	minIssueTypes = 15
)

var update = flag.Bool("update", false, "rewrite docs/checks.md and the golden files")

func TestChecksDocIsCurrent(t *testing.T) {
	all, err := Registry()
	if err != nil {
		t.Fatal(err)
	}
	const path = "../../../../docs/checks.md"
	doc := ChecksDoc(all)
	if *update {
		if err := os.WriteFile(path, []byte(doc), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != doc {
		t.Fatalf("docs/checks.md is stale; run: go test ./internal/audit/project -update (%v)", err)
	}
}

var fixedNow = func() time.Time { return time.Date(2026, 10, 30, 12, 0, 0, 0, time.UTC) }

type expected struct {
	Findings []struct {
		Check string `yaml:"check"`
		File  string `yaml:"file"`
		Line  int    `yaml:"line"`
	} `yaml:"findings"`
}

func key(check, file string, line int) string { return fmt.Sprintf("%s %s:%d", check, file, line) }

// TestBenchmark is the SC2/SC3/SC4 gate. Vulnerable fixtures must produce
// exactly the findings in their EXPECTED.yaml (recall and precision both
// 100%); clean fixtures, after init, must have no finding of medium or
// higher severity and score at least minCleanScore.
func TestBenchmark(t *testing.T) {
	entries, err := os.ReadDir(fixturesDir)
	if err != nil {
		t.Fatal(err)
	}
	type tally struct{ tp, fn, fp int }
	perCheck := map[string]*tally{}
	get := func(id string) *tally {
		if perCheck[id] == nil {
			perCheck[id] = &tally{}
		}
		return perCheck[id]
	}
	vulnTypes := map[string]bool{}

	for _, e := range entries {
		if !e.IsDir() || e.Name() == "empty" {
			continue
		}
		name := e.Name()
		vuln := strings.HasSuffix(name, "-vuln")
		t.Run(name, func(t *testing.T) {
			dir := filepath.Join(fixturesDir, name)
			if !vuln {
				dir = initialized(t, dir)
			}
			rep, err := Audit(context.Background(), dir, Options{ToolVersion: "test", Now: fixedNow})
			if err != nil {
				t.Fatal(err)
			}
			if len(rep.Errors) > 0 {
				t.Fatalf("checks failed to run: %v", rep.Errors)
			}
			if !vuln {
				for _, f := range rep.Findings {
					if f.Severity.AtLeast(audit.Medium) {
						t.Errorf("SC4: %s finding on a clean fixture: %s %s:%d", f.Severity, f.CheckID, f.File, f.Line)
					}
					get(f.CheckID).fp++
				}
				if rep.Score.Overall < minCleanScore {
					t.Errorf("SC2: score %d < %d", rep.Score.Overall, minCleanScore)
				}
				return
			}

			var want expected
			data, err := os.ReadFile(filepath.Join(fixturesDir, name, "EXPECTED.yaml"))
			if err != nil {
				t.Fatal(err)
			}
			if err := yaml.Unmarshal(data, &want); err != nil {
				t.Fatal(err)
			}
			wanted := map[string]bool{}
			for _, w := range want.Findings {
				wanted[key(w.Check, w.File, w.Line)] = true
			}
			got := map[string]bool{}
			for _, f := range rep.Findings {
				k := key(f.CheckID, f.File, f.Line)
				got[k] = true
				vulnTypes[f.CheckID] = true
				if wanted[k] {
					get(f.CheckID).tp++
				} else {
					get(f.CheckID).fp++
					t.Errorf("unexpected finding (false positive, or add it to EXPECTED.yaml): %s", k)
				}
			}
			for _, w := range want.Findings {
				if k := key(w.Check, w.File, w.Line); !got[k] {
					get(w.Check).fn++
					t.Errorf("missed planted issue: %s", k)
				}
			}
		})
	}

	var b strings.Builder
	fmt.Fprintf(&b, "%-36s %4s %4s %4s\n", "check", "TP", "FN", "FP")
	ids := make([]string, 0, len(perCheck))
	for id := range perCheck {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		c := perCheck[id]
		fmt.Fprintf(&b, "%-36s %4d %4d %4d\n", id, c.tp, c.fn, c.fp)
	}
	t.Logf("per-check benchmark:\n%s", b.String())
	// Every check needs fixture coverage, except these, which need state the
	// fixtures cannot hold (unit-tested in audit/checks instead).
	unitOnly := map[string]bool{"quality.low-test-ratio": true}
	all, err := Registry()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range all {
		if !vulnTypes[c.ID] && !unitOnly[c.ID] && !c.Experimental {
			t.Errorf("check %s fires on no vulnerable fixture; plant an issue for it", c.ID)
		}
	}
	if len(vulnTypes) < minIssueTypes {
		t.Errorf("SC3: vulnerable fixtures exercise %d issue types, want >= %d", len(vulnTypes), minIssueTypes)
	}
}

// initialized copies a fixture and runs init on it, as a user would.
func initialized(t *testing.T, src string) string {
	t.Helper()
	dst := copyFixture(t, src)
	plan, err := generate.Build(dst, generate.Options{ToolVersion: "test"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := plan.Apply(func(generate.FilePlan) bool { return true }); err != nil {
		t.Fatal(err)
	}
	return dst
}

func TestReportsMatchSchema(t *testing.T) {
	data, err := os.ReadFile(reportSchema)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	c := jsonschema.NewCompiler()
	c.AssertFormat()
	if err := c.AddResource("audit-report.v1.json", doc); err != nil {
		t.Fatal(err)
	}
	sch, err := c.Compile("audit-report.v1.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"go-api-vuln", "next-app-vuln", "node-api-vuln", "empty"} {
		rep, err := Audit(context.Background(), filepath.Join(fixturesDir, name), Options{ToolVersion: "test", Now: fixedNow})
		if err != nil {
			t.Fatal(err)
		}
		var buf bytes.Buffer
		if err := rep.WriteJSON(&buf); err != nil {
			t.Fatal(err)
		}
		inst, err := jsonschema.UnmarshalJSON(&buf)
		if err != nil {
			t.Fatal(err)
		}
		if err := sch.Validate(inst); err != nil {
			t.Errorf("%s: report violates schema: %v", name, err)
		}
	}

	// The schema is the upload allowlist: a snippet field must be rejected.
	rep, _ := Audit(context.Background(), filepath.Join(fixturesDir, "go-api-vuln"), Options{ToolVersion: "test", Now: fixedNow})
	var buf bytes.Buffer
	_ = rep.WriteJSON(&buf)
	inst, _ := jsonschema.UnmarshalJSON(&buf)
	bad := inst.(map[string]any)
	bad["findings"].([]any)[0].(map[string]any)["snippet"] = "db.Query(q)"
	if err := sch.Validate(bad); err == nil {
		t.Fatal("a finding with a snippet field passed the schema")
	}
	bad["findings"].([]any)[0].(map[string]any)["snippet"] = nil
	delete(bad["findings"].([]any)[0].(map[string]any), "snippet")
	bad["findings"].([]any)[0].(map[string]any)["file"] = "/etc/passwd"
	if err := sch.Validate(bad); err == nil {
		t.Fatal("an absolute path passed the schema")
	}
}

func TestRegistryIsValid(t *testing.T) {
	all, err := Registry()
	if err != nil {
		t.Fatal(err)
	}
	if len(all) < 25 {
		t.Fatalf("only %d checks registered", len(all))
	}
}

// copyFixture copies a fixture into a temporary directory.
func copyFixture(t *testing.T, src string) string {
	t.Helper()
	dst := t.TempDir()
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(dst, rel), 0o750)
		}
		data, err := os.ReadFile(p) //nolint:gosec // test fixture
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dst, rel), data, 0o600)
	})
	if err != nil {
		t.Fatal(err)
	}
	return dst
}

// Line-anchored checks report the line of the call, not a blank line above it
// (a `^\s*` anchor spans newlines and used to report the line before).
func TestAnchoredChecksReportTheMatchingLine(t *testing.T) {
	body := "void f(void) {\n\n    setuid(0);\n\n    umask(0);\n\n    delete p;\n\n    mu.lock();\n}\n"
	tests := []struct {
		name, build, file string
		want              []string
	}{
		{"c", "project(x C)\n", "main.c", []string{"c.setid-unchecked main.c:3", "c.world-writable main.c:5"}},
		{"cpp", "project(x CXX)\n", "main.cpp", []string{
			"cpp.setid-unchecked main.cpp:3", "cpp.world-writable main.cpp:5", "cpp.raw-delete main.cpp:7", "cpp.manual-lock main.cpp:9",
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			for name, content := range map[string]string{"CMakeLists.txt": tt.build, tt.file: body} {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			rep, err := Audit(context.Background(), dir, Options{ToolVersion: "test", Now: fixedNow})
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, f := range rep.Findings {
				if f.File == tt.file {
					got = append(got, key(f.CheckID, f.File, f.Line))
				}
			}
			for _, w := range tt.want {
				if !slices.Contains(got, w) {
					t.Errorf("missing %s in %v", w, got)
				}
			}
		})
	}
}
