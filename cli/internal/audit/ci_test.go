package audit

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/burhon97/senior-kit/cli/internal/detect"
	"github.com/burhon97/senior-kit/cli/internal/scan"
)

func indexOf(t *testing.T, files map[string]string) *scan.FileIndex {
	t.Helper()
	root := t.TempDir()
	for p, body := range files {
		full := filepath.Join(root, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	idx, err := scan.Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	return idx
}

func fingerprints(t *testing.T, src string, fs ...Finding) []string {
	t.Helper()
	idx := indexOf(t, map[string]string{"a.go": src})
	Fingerprint(fs, idx)
	out := make([]string, len(fs))
	for i, f := range fs {
		out[i] = f.Fingerprint
	}
	return out
}

func TestFingerprint(t *testing.T) {
	f := func(line int) Finding { return Finding{CheckID: "go.sql", File: "a.go", Line: line} }
	base := fingerprints(t, "package a\nq := \"x\" + v\n", f(2))[0]
	if len(base) != 32 {
		t.Fatalf("fingerprint %q", base)
	}
	if got := fingerprints(t, "package a\n\n// moved\nq  :=  \"x\" +  v\n", f(4))[0]; got != base {
		t.Error("moving the line or changing its whitespace changed the fingerprint")
	}
	if got := fingerprints(t, "package a\nq := \"y\" + v\n", f(2))[0]; got == base {
		t.Error("editing the flagged line kept the fingerprint")
	}
	other := Finding{CheckID: "go.other", File: "a.go", Line: 2}
	if got := fingerprints(t, "package a\nq := \"x\" + v\n", other)[0]; got == base {
		t.Error("another check on the same line has the same fingerprint")
	}
	dup := fingerprints(t, "package a\nq := \"x\" + v\nq := \"x\" + v\n", f(2), f(3))
	if dup[0] != base || dup[1] == dup[0] {
		t.Errorf("identical lines: %q", dup)
	}
	if got := fingerprints(t, "package a\n", Finding{CheckID: "ai.x"}, Finding{CheckID: "go.sql", File: "gone.go", Line: 9}); got[0] == "" || got[1] == "" {
		t.Error("findings without a readable line still need a fingerprint")
	}
}

func reportWith(fs ...Finding) *Report {
	return NewReport("test", "2026-10-31T00:00:00Z", &detect.Result{}, &Result{}, fs, nil)
}

func TestBaselineApply(t *testing.T) {
	fp := func(n int) string { return fmt.Sprintf("%032x", n) }
	a := Finding{CheckID: "go.sql", Severity: High, Fingerprint: fp(1)}
	b := Finding{CheckID: "go.sql", Severity: Low, Fingerprint: fp(2)}
	base := NewBaseline(reportWith(a, a, b))
	data, err := base.Marshal()
	if err != nil || bytes.Contains(data, []byte("file")) {
		t.Fatalf("baseline holds more than ids and fingerprints:\n%s", data)
	}

	rep := reportWith(a, a, a, Finding{CheckID: "go.new", Severity: Medium, Fingerprint: fp(3)})
	s := base.Apply(rep)
	if s != (BaselineSummary{New: 2, Existing: 2, Fixed: 1}) || rep.Baseline == nil {
		t.Fatalf("summary %+v", s)
	}
	if rep.Findings[2].BaselineState != BaselineNew || rep.Findings[0].BaselineState != BaselineUnchanged {
		t.Fatalf("states %+v", rep.Findings)
	}
	if got := len(rep.NewAtLeast(High)); got != 1 {
		t.Errorf("new at high: %d", got)
	}
	if got := len(rep.NewAtLeast(Low)); got != 2 {
		t.Errorf("new at low: %d", got)
	}
	exp := reportWith(Finding{CheckID: "go.x", Severity: Critical, Experimental: true})
	if got := len(exp.NewAtLeast(Low)); got != 0 {
		t.Error("experimental findings must not fail the gate")
	}
}

func TestLoadBaselineRejectsMalformedFiles(t *testing.T) {
	ok := `{"schemaVersion":1,"findings":[{"checkId":"go.sql","fingerprint":"` + strings.Repeat("a", 32) + `"}]}`
	for name, tc := range map[string]struct{ body, want string }{
		"valid":         {ok, ""},
		"unknown field": {`{"schemaVersion":1,"findings":[],"file":"x"}`, "unknown field"},
		"version":       {`{"schemaVersion":2,"findings":[]}`, "schemaVersion 2 is not supported"},
		"fingerprint":   {`{"schemaVersion":1,"findings":[{"checkId":"go.sql","fingerprint":"zz"}]}`, "findings[0]"},
		"check id":      {`{"schemaVersion":1,"findings":[{"checkId":"Bad","fingerprint":"` + strings.Repeat("a", 32) + `"}]}`, "findings[0]"},
		"trailing":      {ok + ok, "trailing data"},
		"not json":      {"x", "not a SeniorKit baseline"},
		"too large":     {strings.Repeat(" ", maxBaselineSize+1), "larger than"},
	} {
		path := filepath.Join(t.TempDir(), "b.json")
		if err := os.WriteFile(path, []byte(tc.body), 0o600); err != nil {
			t.Fatal(err)
		}
		_, err := LoadBaseline(path)
		switch {
		case tc.want == "" && err != nil:
			t.Errorf("%s: %v", name, err)
		case tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), path)):
			t.Errorf("%s: err = %v, want %q and the path", name, err, tc.want)
		}
	}
	if _, err := LoadBaseline(filepath.Join(t.TempDir(), "missing.json")); err == nil {
		t.Error("a missing baseline must be an error, not an empty baseline")
	}
}

type sarifDoc struct {
	Runs []struct {
		Tool struct {
			Driver struct {
				Rules []struct {
					ID         string
					Properties map[string]any
				}
			}
		}
		Invocations []struct {
			ToolExecutionNotifications []any
		}
		Results []struct {
			RuleID       string
			RuleIndex    int
			Level        string
			Message      struct{ Text string }
			Suppressions []struct{ Kind, Justification string }
			Locations    []struct {
				PhysicalLocation struct {
					ArtifactLocation struct{ URI string }
					Region           struct{ StartLine int }
				}
			}
		}
	}
}

func TestWriteSARIF(t *testing.T) {
	idx := indexOf(t, map[string]string{
		"package.json":     `{"workspaces":["web"]}`,
		"web/package.json": `{}`,
		"web/CLAUDE.md":    "x",
		"src/a b#.ts":      "x",
	})
	ran := []Meta{
		{ID: "ai.missing-x", Category: AISetup, Severity: Medium, Confidence: 1, Title: "missing x", Fix: "add x"},
		{ID: "ts.eval", Category: Security, Severity: High, Confidence: 0.6, Title: "eval", Fix: "remove eval"},
	}
	kept := []Finding{
		{CheckID: "ts.eval", Category: Security, Severity: High, File: "src/a b#.ts", Line: 3, Message: "eval", Fingerprint: strings.Repeat("b", 32)},
		{CheckID: "ai.missing-x", Category: AISetup, Severity: Medium, Message: "missing x"},
		{CheckID: "ai.missing-x", Category: AISetup, Severity: Medium, File: "web", Message: "missing x"},
		{CheckID: ExpiredCheckID, Category: Quality, Severity: Low, File: IgnoreFile, Message: "expired", Fix: "renew"},
	}
	sup := []Suppressed{
		{CheckID: "ts.eval", File: "src/a b#.ts", Line: 9, Reason: "sandboxed"},
		{CheckID: "ts.eval", File: "src/a b#.ts", Line: 12, Reason: "test only", Inline: true},
	}
	rep := NewReport("1.2.3", "t", &detect.Result{}, &Result{Ran: ran, Errors: []error{fmt.Errorf("x: boom")}}, kept, sup)
	rep.Index = idx
	var buf bytes.Buffer
	if err := rep.WriteSARIF(&buf); err != nil {
		t.Fatal(err)
	}
	var doc sarifDoc
	if err := json.Unmarshal(buf.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	run := doc.Runs[0]
	if len(run.Tool.Driver.Rules) != 3 {
		t.Fatalf("rules: %+v", run.Tool.Driver.Rules)
	}
	for _, r := range run.Results {
		if run.Tool.Driver.Rules[r.RuleIndex].ID != r.RuleID {
			t.Errorf("ruleIndex %d does not point at %s", r.RuleIndex, r.RuleID)
		}
	}
	if sev := run.Tool.Driver.Rules[2].Properties["security-severity"]; sev != "8.0" {
		t.Errorf("security-severity = %v", sev)
	}
	if len(run.Invocations[0].ToolExecutionNotifications) != 1 {
		t.Error("check errors must become notifications")
	}

	loc := func(i int) (string, int) {
		l := run.Results[i].Locations[0].PhysicalLocation
		return l.ArtifactLocation.URI, l.Region.StartLine
	}
	for i, want := range []struct {
		uri   string
		line  int
		level string
	}{
		{"src/a%20b%23.ts", 3, "error"},
		{"package.json", 1, "warning"},  // root has no CLAUDE.md: its manifest
		{"web/CLAUDE.md", 1, "warning"}, // a workspace directory: its config
		{".seniorkit/audit-ignore.yaml", 1, "note"},
	} {
		if uri, line := loc(i); uri != want.uri || line != want.line || run.Results[i].Level != want.level {
			t.Errorf("result %d: %s:%d %s, want %+v", i, uri, line, run.Results[i].Level, want)
		}
	}
	if !strings.Contains(run.Results[2].Message.Text, "applies to web/") {
		t.Errorf("anchored message: %q", run.Results[2].Message.Text)
	}
	if s := run.Results[4].Suppressions; len(s) != 1 || s[0].Kind != "external" || s[0].Justification != "sandboxed" {
		t.Errorf("file suppression: %+v", s)
	}
	if s := run.Results[5].Suppressions; len(s) != 1 || s[0].Kind != "inSource" {
		t.Errorf("inline suppression: %+v", s)
	}
}

func TestWriteMarkdown(t *testing.T) {
	var fs []Finding
	for i := range 2000 {
		fs = append(fs, Finding{CheckID: "ts.eval", Category: Security, Severity: High, Confidence: 1,
			File: fmt.Sprintf("src/[x](https://evil.example)<img src=x>|%d.ts", i), Line: i + 1, Message: "eval", Fix: "remove `eval`"})
	}
	rep := reportWith(fs...)
	NewBaseline(reportWith()).Apply(rep)
	var buf bytes.Buffer
	rep.WriteMarkdown(&buf)
	out := buf.String()
	if buf.Len() > 64<<10 {
		t.Fatalf("summary is %d bytes for 2000 findings", buf.Len())
	}
	for _, want := range []string{"## SeniorKit audit:", "2000 high", "2000 new", "### Fix these first", "remove `eval`", "…and 1980 more"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q", want)
		}
	}
	for _, banned := range []string{"](https", "<img", "x>|"} {
		if strings.Contains(out, banned) {
			t.Errorf("file name was not escaped: %q in\n%s", banned, out)
		}
	}
}

func TestParseSeverity(t *testing.T) {
	if s, err := ParseSeverity("medium"); err != nil || s != Medium {
		t.Fatal(s, err)
	}
	if _, err := ParseSeverity("severe"); err == nil {
		t.Fatal("accepted an unknown severity")
	}
}
