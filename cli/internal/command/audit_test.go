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
