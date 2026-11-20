package audit

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/burhon97/senior-kit/cli/internal/detect"
	"github.com/burhon97/senior-kit/cli/internal/scan"
)

func check(id string, sev Severity, n int) *Check {
	c := &Check{Meta: Meta{ID: id, Category: Security, Severity: sev, Confidence: 1, Title: id, Fix: "fix"}}
	c.Run = func(context.Context, *Input) ([]Finding, error) {
		var out []Finding
		for i := range n {
			out = append(out, c.Finding("f.go", n-i))
		}
		return out, nil
	}
	return c
}

func TestRunIsDeterministic(t *testing.T) {
	checks := []*Check{check("z.low", Low, 3), check("a.high", High, 2), check("m.med", Medium, 1)}
	skipped := check("x.skip", Critical, 1)
	skipped.Applies = func(*Input) bool { return false }
	failing := check("b.fail", Low, 0)
	failing.Run = func(context.Context, *Input) ([]Finding, error) { return nil, errors.New("boom") }
	checks = append(checks, skipped, failing)

	var first string
	for i := range 20 {
		res, err := Run(context.Background(), &Input{}, checks, 4)
		if err != nil {
			t.Fatal(err)
		}
		got := fmt.Sprint(res.Findings, res.Ran, res.Errors)
		if i == 0 {
			first = got
			if res.Findings[0].CheckID != "a.high" || res.Findings[0].Line != 1 || len(res.Findings) != 6 {
				t.Fatalf("order: %+v", res.Findings)
			}
			if len(res.Ran) != 4 || len(res.Errors) != 1 || !strings.Contains(res.Errors[0].Error(), "b.fail: boom") {
				t.Fatalf("ran %v errors %v", res.Ran, res.Errors)
			}
		} else if got != first {
			t.Fatal("output depends on scheduling")
		}
	}
}

func TestRunStopsOnCancel(t *testing.T) {
	blocking := func(id string) *Check {
		c := check(id, Low, 0)
		c.Run = func(ctx context.Context, _ *Input) ([]Finding, error) {
			<-ctx.Done()
			return nil, ctx.Err()
		}
		return c
	}
	var checks []*Check
	for i := range 50 {
		checks = append(checks, blocking(fmt.Sprintf("c.%d", i)))
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		_, err := Run(ctx, &Input{}, checks, 4)
		done <- err
	}()
	time.Sleep(20 * time.Millisecond)
	start := time.Now()
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("got %v", err)
		}
		if d := time.Since(start); d > 100*time.Millisecond {
			t.Fatalf("took %s to stop", d)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("did not stop")
	}
}

func f(id string, cat Category, sev Severity, conf float64) Finding {
	return Finding{CheckID: id, Category: cat, Severity: sev, Confidence: conf}
}

func TestComputeScore(t *testing.T) {
	for _, tc := range []struct {
		name     string
		fs       []Finding
		overall  int
		security int
	}{
		{"clean", nil, 100, 100},
		{"one high", []Finding{f("a.x", Security, High, 1)}, 95, 90},
		{"confidence scales", []Finding{f("a.x", Security, High, 0.5)}, 98, 95},
		{"per-check cap", []Finding{f("a.x", Security, Low, 1), f("a.x", Security, Low, 1), f("a.x", Security, Low, 1)}, 99, 98},
		{"floor at zero", []Finding{
			f("a.1", Security, Critical, 1), f("a.1", Security, Critical, 1), f("a.2", Security, Critical, 1), f("a.2", Security, Critical, 1),
			f("a.3", Security, Critical, 1),
		}, 50, 0},
		{"experimental ignored", []Finding{{CheckID: "a.x", Category: Security, Severity: Critical, Confidence: 1, Experimental: true}}, 100, 100},
		{"other categories", []Finding{f("q.x", Quality, Medium, 1), f("ai.x", AISetup, High, 1)}, 97, 100},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := ComputeScore(tc.fs)
			if s.Overall != tc.overall || s.Categories[Security] != tc.security {
				t.Fatalf("got %+v, want overall %d security %d", s, tc.overall, tc.security)
			}
			if again := ComputeScore(tc.fs); again.Overall != s.Overall {
				t.Fatal("not deterministic")
			}
		})
	}
}

func TestMetaValidate(t *testing.T) {
	ok := Meta{ID: "a.b", Category: Quality, Severity: Low, Confidence: 1, Title: "t", Fix: "f"}
	if err := ok.Validate(); err != nil {
		t.Fatal(err)
	}
	for name, m := range map[string]Meta{
		"id":         {ID: "Bad", Category: Quality, Severity: Low, Confidence: 1, Title: "t", Fix: "f"},
		"category":   {ID: "a.b", Category: "x", Severity: Low, Confidence: 1, Title: "t", Fix: "f"},
		"severity":   {ID: "a.b", Category: Quality, Severity: "info", Confidence: 1, Title: "t", Fix: "f"},
		"confidence": {ID: "a.b", Category: Quality, Severity: Low, Confidence: 0, Title: "t", Fix: "f"},
		"fix":        {ID: "a.b", Category: Quality, Severity: Low, Confidence: 1, Title: "t"},
	} {
		if m.Validate() == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func project(t *testing.T, files map[string]string) (string, *scan.FileIndex) {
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
	return root, idx
}

func TestSuppressions(t *testing.T) {
	root, idx := project(t, map[string]string{
		IgnoreFile: `ignore:
  - check: go.sql-string-build
    path: "internal/legacy/**"
    reason: legacy importer, inputs are internal
  - check: quality.no-ci
    reason: CI runs in the monorepo
    expires: 2026-01-01
`,
		"a.go": "package a\n// seniorkit-ignore go.shell-exec: admin-only maintenance tool\nexec()\nother() // seniorkit-ignore go.weak-rand-token:\n",
	})
	s, err := LoadSuppressions(root)
	if err != nil {
		t.Fatal(err)
	}
	fs := []Finding{
		{CheckID: "go.sql-string-build", File: "internal/legacy/x.go", Line: 3, Severity: High},
		{CheckID: "go.sql-string-build", File: "internal/api/x.go", Line: 3, Severity: High},
		{CheckID: "go.shell-exec", File: "a.go", Line: 3, Severity: High},
		{CheckID: "go.weak-rand-token", File: "a.go", Line: 4, Severity: Medium}, // inline without a reason
		{CheckID: "quality.no-ci", Severity: Low},                                // its suppression expired
	}
	kept, sup := s.Apply(fs, idx, time.Date(2026, 10, 30, 0, 0, 0, 0, time.UTC))
	var keptIDs []string
	for _, k := range kept {
		keptIDs = append(keptIDs, k.CheckID+" "+k.File)
	}
	want := "go.sql-string-build internal/api/x.go|go.weak-rand-token a.go|audit.expired-suppression .seniorkit/audit-ignore.yaml|quality.no-ci "
	if got := strings.Join(keptIDs, "|"); got != want {
		t.Fatalf("kept:\n%s\nwant:\n%s", got, want)
	}
	if len(sup) != 2 || sup[0].Reason != "legacy importer, inputs are internal" || !sup[1].Inline || sup[1].Reason != "admin-only maintenance tool" {
		t.Fatalf("suppressed %+v", sup)
	}
}

func TestSuppressionsRejectMissingReason(t *testing.T) {
	for name, body := range map[string]string{
		"reason": "ignore:\n  - check: go.shell-exec\n",
		"check":  "ignore:\n  - reason: because\n",
		"date":   "ignore:\n  - check: a.b\n    reason: r\n    expires: tomorrow\n",
	} {
		root, _ := project(t, map[string]string{IgnoreFile: body})
		if _, err := LoadSuppressions(root); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestReportText(t *testing.T) {
	res := &Result{Ran: []Meta{{ID: "go.shell-exec", Category: Security, Severity: High, Title: "Shell"}}}
	kept := []Finding{
		{CheckID: "go.shell-exec", Category: Security, Severity: High, Confidence: 1, File: "a.go", Line: 3, Message: "Shell command built from a variable", Fix: "Call the program directly."},
		{CheckID: "quality.no-ci", Category: Quality, Severity: Low, Confidence: 1, Message: "No CI", Fix: "Add CI."},
		{CheckID: "x.new", Category: Security, Severity: Medium, Confidence: 1, Message: "New check", Fix: "f", Experimental: true},
	}
	det := &detect.Result{Packs: []detect.PackRef{{ID: "go", Version: "0.1.0"}}}
	r := NewReport("test", "2026-10-30T12:00:00Z", det, res, kept, []Suppressed{{CheckID: "a.b", Reason: "r"}})
	var b bytes.Buffer
	r.WriteText(&b)
	want := `SeniorKit audit score: 95/100
  Security   90
  AI setup  100
  Quality    99

Fix these first:
  1. [high] Shell command built from a variable (a.go:3)
     Call the program directly.
  2. [low] No CI
     Add CI.

HIGH (1)
  go.shell-exec                      Shell command built from a variable (a.go:3)

MEDIUM (1)
  x.new                              New check (experimental, not scored)

LOW (1)
  quality.no-ci                      No CI

3 finding(s), 1 suppressed, 1 check(s) run.
`
	if b.String() != want {
		t.Fatalf("got:\n%s\nwant:\n%s", b.String(), want)
	}
	if r.Summary[High] != 1 || r.Summary[Critical] != 0 {
		t.Fatalf("summary %v", r.Summary)
	}
}

func TestIsTestFile(t *testing.T) {
	for p, want := range map[string]bool{
		"a_test.go": true, "src/a.test.ts": true, "x.spec.tsx": true, "tests/route.ts": true, "pkg/testdata/x.go": true,
		"src/a.ts": false, "internal/testing/x.go": false, "attest.go": false,
		"src/parser_test.cc": true, "src/parser_unittest.cpp": true, "src/test_kv.c": true,
		"src/parser.cc": false, "src/latest.cpp": false, "src/contest_test.h": false,
		"src/Shop.Tests/OrderServiceTests.cs": true, "src/Shop.UnitTests/Orders/Fakes.cs": true, "src/Shop.Api/OrderTest.cs": true,
		"src/Shop.Api/Contest.cs": false, "src/Shop.Api/Orders/OrderService.cs": false, "src/Tests.md": false,
		"src/notes/tests.rs": true, "src/parser_test.rs": true, "tests/api.rs": true, "src/contests.rs": false, "src/lib.rs": false,
		"axum/src/test_helpers/client.rs": true, "internal/testutil/db.go": true,
	} {
		if IsTestFile(p) != want {
			t.Errorf("IsTestFile(%q) = %v", p, !want)
		}
	}
}

func TestReportJSONAndErrors(t *testing.T) {
	res := &Result{Errors: []error{errors.New("go.x: parse failed")}}
	r := NewReport("test", "2026-10-30T12:00:00Z", &detect.Result{}, res, nil, nil)
	var b bytes.Buffer
	r.WriteText(&b)
	if !strings.Contains(b.String(), "No findings.") || !strings.Contains(b.String(), "warning: check failed to run: go.x: parse failed") ||
		!strings.Contains(b.String(), "No source code or manifest of a known language found") {
		t.Fatalf("text:\n%s", b.String())
	}
	b.Reset()
	if err := r.WriteJSON(&b); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"findings": []`, `"suppressed": []`, `"facets": {}`, `"critical": 0`, `"overall": 100`} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("JSON missing %s:\n%s", want, b.String())
		}
	}
}

func TestTopIsOnePerCheckByImpact(t *testing.T) {
	r := &Report{Findings: []Finding{
		{CheckID: "ai.x", Category: AISetup, Severity: High, Confidence: 1},
		{CheckID: "sec.y", Category: Security, Severity: High, Confidence: 0.9},
		{CheckID: "sec.y", Category: Security, Severity: High, Confidence: 0.9, Line: 2},
		{CheckID: "exp.z", Category: Security, Severity: Critical, Confidence: 1, Experimental: true},
	}}
	top := r.Top(5)
	if len(top) != 2 || top[0].CheckID != "sec.y" || top[1].CheckID != "ai.x" {
		t.Fatalf("got %+v", top)
	}
}

func TestMemoRunsOnce(t *testing.T) {
	in := &Input{}
	var calls atomic.Int32
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			if v := in.Memo("k", func() any { calls.Add(1); return 42 }); v != 42 {
				t.Error("wrong value")
			}
		})
	}
	wg.Wait()
	if calls.Load() != 1 || in.HasPack("x") {
		t.Fatalf("calls %d", calls.Load())
	}
}

func TestFilesAndGrep(t *testing.T) {
	_, idx := project(t, map[string]string{"src/a.ts": "one\nTODO\n", "src/a.test.ts": "TODO\n", "src/b.go": "TODO\n"})
	files := Files(idx, []string{"**/*.ts"}, nil, false)
	if len(files) != 1 || files[0] != "src/a.ts" {
		t.Fatalf("files %v", files)
	}
	ms, err := Grep(context.Background(), idx, Files(idx, []string{"**/*"}, []string{"**/*.go"}, true), regexp.MustCompile("TODO"))
	if err != nil || len(ms) != 2 || ms[1].File != "src/a.ts" || ms[1].Line != 2 {
		t.Fatalf("matches %+v %v", ms, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Grep(ctx, idx, files, regexp.MustCompile("x")); err == nil {
		t.Fatal("cancelled grep succeeded")
	}
}

// A group named "at" moves the reported line to where it starts, so a
// pattern can require something on the line before its finding.
func TestGrepReportsTheAtGroupLine(t *testing.T) {
	root := t.TempDir()
	src := "contract C {\n    function f() external {\n        (bool ok, ) =\n            to.call(data);\n        to.call(data);\n    }\n}\n"
	if err := os.WriteFile(filepath.Join(root, "C.sol"), []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	idx, err := scan.Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	re := regexp.MustCompile(`(?m)[;{}][ \t]*\n(?P<at>[ \t]*to\.call\()`)
	ms, err := Grep(context.Background(), idx, []string{"C.sol"}, re)
	if err != nil {
		t.Fatal(err)
	}
	if len(ms) != 1 || ms[0].Line != 5 {
		t.Fatalf("matches = %+v, want one on line 5", ms)
	}
}
