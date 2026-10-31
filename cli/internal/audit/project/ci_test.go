package project

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/burhon97/senior-kit/cli/internal/audit"
)

const sarifSchema = "../testdata/sarif-schema-2.1.0.json"

func compileSARIF(t *testing.T) *jsonschema.Schema {
	t.Helper()
	data, err := os.ReadFile(sarifSchema)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	c := jsonschema.NewCompiler()
	if err := c.AddResource("sarif-schema-2.1.0.json", doc); err != nil {
		t.Fatal(err)
	}
	sch, err := c.Compile("sarif-schema-2.1.0.json")
	if err != nil {
		t.Fatal(err)
	}
	return sch
}

func sarifOf(t *testing.T, rep *audit.Report) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := rep.WriteSARIF(&buf); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// TestSARIFMatchesSchema is SC14's automated part: every fixture's SARIF
// validates against the official 2.1.0 schema, every result has a file
// and line, and nothing copies code.
func TestSARIFMatchesSchema(t *testing.T) {
	sch := compileSARIF(t)
	entries, err := os.ReadDir(fixturesDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		t.Run(e.Name(), func(t *testing.T) {
			rep, err := Audit(context.Background(), filepath.Join(fixturesDir, e.Name()), Options{ToolVersion: "test", Now: fixedNow})
			if err != nil {
				t.Fatal(err)
			}
			data := sarifOf(t, rep)
			inst, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			if err := sch.Validate(inst); err != nil {
				t.Fatalf("SC14: SARIF violates the schema: %v", err)
			}
			for _, banned := range []string{`"snippet"`, `"contextRegion"`, `"originalUriBaseIds"`} {
				if bytes.Contains(data, []byte(banned)) {
					t.Errorf("SARIF contains %s", banned)
				}
			}
			var log struct {
				Runs []struct {
					Results []struct {
						Locations []struct {
							PhysicalLocation struct {
								ArtifactLocation struct{ URI string }
								Region           struct{ StartLine int }
							}
						}
					}
				}
			}
			if err := json.Unmarshal(data, &log); err != nil {
				t.Fatal(err)
			}
			if got := len(log.Runs[0].Results); got != len(rep.Findings)+len(rep.Suppressed) {
				t.Fatalf("%d results for %d findings and %d suppressed", got, len(rep.Findings), len(rep.Suppressed))
			}
			for _, r := range log.Runs[0].Results {
				loc := r.Locations[0].PhysicalLocation
				if loc.ArtifactLocation.URI == "" || strings.HasPrefix(loc.ArtifactLocation.URI, "/") || loc.Region.StartLine < 1 {
					t.Errorf("result without a relative file and line: %+v", loc)
				}
			}
		})
	}
}

func TestSARIFGolden(t *testing.T) {
	rep, err := Audit(context.Background(), filepath.Join(fixturesDir, "go-api-vuln"), Options{ToolVersion: "test", Now: fixedNow})
	if err != nil {
		t.Fatal(err)
	}
	got := sarifOf(t, rep)
	const golden = "testdata/go-api-vuln.sarif"
	if *update {
		if err := os.MkdirAll("testdata", 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(golden, got, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("SARIF differs from %s; run: go test ./internal/audit/project -update (%v)", golden, err)
	}
}

// TestBaselineRoundTrip is SC15: unchanged code has no new findings, lines
// inserted above a finding keep it old, and a planted issue is new.
func TestBaselineRoundTrip(t *testing.T) {
	dir := copyFixture(t, filepath.Join(fixturesDir, "go-api-vuln"))
	audited := func() *audit.Report {
		t.Helper()
		rep, err := Audit(context.Background(), dir, Options{ToolVersion: "test", Now: fixedNow})
		if err != nil {
			t.Fatal(err)
		}
		return rep
	}
	data, err := audit.NewBaseline(audited()).Marshal()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "baseline.json")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	base, err := audit.LoadBaseline(path)
	if err != nil {
		t.Fatal(err)
	}

	rep := audited()
	if s := base.Apply(rep); s.New != 0 || s.Fixed != 0 || s.Existing != len(rep.Findings) {
		t.Fatalf("unchanged code: %+v", s)
	}

	store := filepath.Join(dir, "internal", "store", "store.go")
	src, err := os.ReadFile(store) //nolint:gosec // test fixture copy
	if err != nil {
		t.Fatal(err)
	}
	shifted := strings.Replace(string(src), "// Store reads users", "// Padding.\n// More padding.\n\n// Store reads users", 1)
	if err := os.WriteFile(store, []byte(shifted), 0o600); err != nil {
		t.Fatal(err)
	}
	if s := base.Apply(audited()); s.New != 0 || s.Fixed != 0 {
		t.Fatalf("SC15: inserting lines made findings new: %+v", s)
	}

	planted := shifted + "\nfunc (s *Store) Count(table string) {\n\t_, _ = s.db.Query(\"SELECT count(*) FROM \" + table)\n}\n"
	if err := os.WriteFile(store, []byte(planted), 0o600); err != nil {
		t.Fatal(err)
	}
	rep = audited()
	s := base.Apply(rep)
	fresh := rep.NewAtLeast(audit.Medium)
	if s.New != 1 || len(fresh) != 1 || fresh[0].File != "internal/store/store.go" {
		t.Fatalf("SC15: planted issue: %+v, new %+v", s, fresh)
	}
}
