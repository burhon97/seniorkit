package command

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const vulnFixture = "../../../testdata/fixtures/go-api-vuln"

func TestAuditCommand(t *testing.T) {
	out, err := execute(t, "", "audit", "--dir", vulnFixture)
	if err != nil || !strings.Contains(out, "SeniorKit audit score:") || !strings.Contains(out, "Fix these first:") {
		t.Fatalf("text: %v\n%s", err, out)
	}

	out, err = execute(t, "", "audit", "--dir", vulnFixture, "--format", "json")
	if err != nil {
		t.Fatal(err)
	}
	var rep struct {
		Score struct {
			Overall int `json:"overall"`
		} `json:"score"`
		Findings []json.RawMessage `json:"findings"`
	}
	if err := json.Unmarshal([]byte(out), &rep); err != nil || len(rep.Findings) == 0 {
		t.Fatalf("json: %v\n%s", err, out)
	}

	_, err = execute(t, "", "audit", "--dir", vulnFixture, "--fail-under", "80")
	if exitCode(err) != ExitBelowThreshold {
		t.Fatalf("score %d with --fail-under 80: exit %d", rep.Score.Overall, exitCode(err))
	}
	if _, err := execute(t, "", "audit", "--dir", vulnFixture, "--fail-under", "10"); err != nil {
		t.Fatalf("--fail-under 10: %v", err)
	}
	for _, args := range [][]string{{"--format", "xml"}, {"--fail-under", "101"}} {
		if _, err := execute(t, "", append([]string{"audit", "--dir", vulnFixture}, args...)...); exitCode(err) != ExitFailure {
			t.Errorf("%v: exit %d", args, exitCode(err))
		}
	}
}

func TestAuditBadSuppressionFile(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, ".seniorkit", "audit-ignore.yaml"), "ignore:\n  - check: go.shell-exec\n")
	_, err := execute(t, "", "audit", "--dir", dir)
	if exitCode(err) != ExitFailure || !strings.Contains(err.Error(), "reason") {
		t.Fatalf("got %v", err)
	}
}

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestAuditCIOutputs(t *testing.T) {
	tmp := t.TempDir()
	sarif := filepath.Join(tmp, "out.sarif")
	if out, err := execute(t, "", "audit", "--dir", vulnFixture, "--format", "sarif", "--output", sarif); err != nil || out != "" {
		t.Fatalf("sarif to file: %v, stdout %q", err, out)
	}
	data, err := os.ReadFile(sarif) //nolint:gosec // test temp file
	if err != nil || !strings.Contains(string(data), `"version": "2.1.0"`) {
		t.Fatalf("sarif file: %v", err)
	}
	out, err := execute(t, "", "audit", "--dir", vulnFixture, "--format", "markdown")
	if err != nil || !strings.HasPrefix(out, "## SeniorKit audit:") {
		t.Fatalf("markdown: %v\n%s", err, out)
	}
	if _, err := execute(t, "", "audit", "--dir", vulnFixture, "--output", filepath.Join(tmp, "missing", "x")); exitCode(err) != ExitFailure {
		t.Fatalf("unwritable --output: exit %d", exitCode(err))
	}
}

func TestAuditBaselineGate(t *testing.T) {
	base := filepath.Join(t.TempDir(), "baseline.json")
	out, err := execute(t, "", "audit", "--dir", vulnFixture, "--write-baseline", base, "--format", "json")
	if err != nil || !strings.Contains(out, "Wrote a baseline of") {
		t.Fatalf("write: %v\n%s", err, out)
	}

	// Without a baseline every finding is new.
	out, err = execute(t, "", "audit", "--dir", vulnFixture, "--fail-on-new", "high")
	if exitCode(err) != ExitBelowThreshold || !strings.Contains(out, "at high or above (--fail-on-new high)") {
		t.Fatalf("no baseline: exit %d\n%s", exitCode(err), out)
	}
	out, err = execute(t, "", "audit", "--dir", vulnFixture, "--baseline", base, "--fail-on-new", "low")
	if err != nil || !strings.Contains(out, "0 new,") || !strings.Contains(out, "(in baseline)") {
		t.Fatalf("with baseline: %v\n%s", err, out)
	}
	out, err = execute(t, "", "audit", "--dir", vulnFixture, "--baseline", base, "--format", "sarif")
	if err != nil || !strings.Contains(out, `"baselineState": "unchanged"`) {
		t.Fatalf("sarif baseline state: %v", err)
	}

	empty := filepath.Join(t.TempDir(), "empty.json")
	writeTestFile(t, empty, `{"schemaVersion":1,"findings":[]}`)
	if _, err := execute(t, "", "audit", "--dir", vulnFixture, "--baseline", empty, "--fail-on-new", "medium"); exitCode(err) != ExitBelowThreshold {
		t.Fatalf("empty baseline: exit %d", exitCode(err))
	}

	for name, args := range map[string][]string{
		"bad severity":   {"--fail-on-new", "severe"},
		"bad baseline":   {"--baseline", vulnFixture + "/go.mod"},
		"both baselines": {"--baseline", base, "--write-baseline", base},
		"bad format":     {"--format", "html"},
	} {
		if _, err := execute(t, "", append([]string{"audit", "--dir", vulnFixture}, args...)...); exitCode(err) != ExitFailure {
			t.Errorf("%s: exit %d", name, exitCode(err))
		}
	}
}

// A check that failed to run has no findings and so raises the score: with a
// CI gate set the audit fails instead of passing on it; without one it warns.
func TestAuditGateFailsWhenACheckCannotRun(t *testing.T) {
	dir := goProject(t)
	if err := os.MkdirAll(filepath.Join(dir, ".seniorkit"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".seniorkit", "secrets-allow.yaml"), []byte("allow: [\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := execute(t, "", "audit", "--dir", dir); err != nil {
		t.Fatalf("without a gate: %v\n%s", err, out)
	}
	for _, gate := range [][]string{{"--fail-under", "1"}, {"--fail-on-new", "critical"}} {
		out, err := execute(t, "", append([]string{"audit", "--dir", dir}, gate...)...)
		if exitCode(err) != ExitFailure || !strings.Contains(out, "failed to run") || !strings.Contains(out, "security.hardcoded-secret") {
			t.Errorf("%v: exit %d\n%s", gate, exitCode(err), out)
		}
	}
}
