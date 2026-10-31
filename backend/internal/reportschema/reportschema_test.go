package reportschema

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
)

func TestSchemaCopyMatchesRepository(t *testing.T) {
	want, err := os.ReadFile("../../../schemas/audit-report.v1.json")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(want, schemaJSON) {
		t.Fatal("internal/reportschema/audit-report.v1.json differs from /schemas; copy it again")
	}
}

const valid = `{
  "schemaVersion": 1, "toolVersion": "v0.1.0", "generatedAt": "2026-10-30T12:00:00Z",
  "packs": [{"id": "go", "version": "0.1.0"}], "facets": {"language": ["go"]},
  "score": {"overall": 72, "categories": {"security": 60, "ai_setup": 90, "quality": 80}},
  "summary": {"critical": 0, "high": 1, "medium": 0, "low": 0},
  "findings": [{"checkId": "go.shell-exec", "category": "security", "severity": "high", "confidence": 0.9,
    "file": "internal/admin/admin.go", "line": 12, "message": "Shell command built from a variable", "fix": "Call it directly."}],
  "suppressed": [], "checks": [{"id": "go.shell-exec", "category": "security", "severity": "high", "title": "Shell"}], "errors": []
}`

func mutate(t *testing.T, f func(map[string]any)) []byte {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(valid), &m); err != nil {
		t.Fatal(err)
	}
	f(m)
	b, _ := json.Marshal(m)
	return b
}

func finding(m map[string]any) map[string]any { return m["findings"].([]any)[0].(map[string]any) }

func TestValidate(t *testing.T) {
	if err := Validate([]byte(valid)); err != nil {
		t.Fatal(err)
	}
	// v0.2 CLIs may send the optional fields added after v0.1.
	newer := mutate(t, func(m map[string]any) {
		finding(m)["fingerprint"] = "0123456789abcdef0123456789abcdef"
		finding(m)["baselineState"] = "new"
	})
	if err := Validate(newer); err != nil {
		t.Fatalf("optional fingerprint fields rejected: %v", err)
	}
	for name, f := range map[string]func(map[string]any){
		"bad fingerprint": func(m map[string]any) { finding(m)["fingerprint"] = "if err != nil {" },
		"snippet field":   func(m map[string]any) { finding(m)["snippet"] = "exec.Command(\"sh\", \"-c\", cmd)" },
		"source field":    func(m map[string]any) { m["source"] = "package main" },
		"absolute path":   func(m map[string]any) { finding(m)["file"] = "/home/me/app/main.go" },
		"windows path":    func(m map[string]any) { finding(m)["file"] = `C:\app\main.go` },
		"parent path":     func(m map[string]any) { finding(m)["file"] = "../../etc/passwd" },
		"score range":     func(m map[string]any) { m["score"].(map[string]any)["overall"] = 101 },
		"schema version":  func(m map[string]any) { m["schemaVersion"] = 2 },
		"bad date":        func(m map[string]any) { m["generatedAt"] = "yesterday" },
		"missing summary": func(m map[string]any) { delete(m, "summary") },
		"long message":    func(m map[string]any) { finding(m)["message"] = strings.Repeat("x", 301) },
	} {
		t.Run(name, func(t *testing.T) {
			err := Validate(mutate(t, f))
			var se *Error
			if !errors.As(err, &se) || len(se.Fields) == 0 {
				t.Fatalf("want a field error, got %v", err)
			}
		})
	}
	if err := Validate([]byte("{nope")); err == nil {
		t.Fatal("invalid JSON accepted")
	}
}

func TestTooManyFindings(t *testing.T) {
	b := mutate(t, func(m map[string]any) {
		f := finding(m)
		var fs []any
		for range 2001 {
			fs = append(fs, f)
		}
		m["findings"] = fs
	})
	if err := Validate(b); err == nil {
		t.Fatal("2001 findings accepted")
	}
}

func TestSummarize(t *testing.T) {
	s, err := Summarize([]byte(valid))
	if err != nil || s.Score != 72 || s.Findings != 1 || s.ToolVersion != "v0.1.0" {
		t.Fatalf("%+v %v", s, err)
	}
}
