//go:build !windows

package command

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

// fixProject is a Go project whose only missing tool is govulncheck, with a
// PATH of fake programs: `go install` "installs" govulncheck by writing it.
func fixProject(t *testing.T) (dir, bin string) {
	t.Helper()
	dir, bin = t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module x\n\ngo 1.27\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	scripts := map[string]string{
		"seniorkit": `echo '{"version":"dev"}'`,
		"git":       "exit 0",
		"go":        `if [ "$1" = install ]; then echo "fake go install $2"; printf '#!/bin/sh\nexit 0\n' > "` + bin + `/govulncheck"; /bin/chmod +x "` + bin + `/govulncheck"; fi`,
	}
	for name, body := range scripts {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil { //nolint:gosec // G306: test scripts must be executable
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin)
	if out, err := execute(t, "", "init", "--dir", dir, "--yes"); err != nil {
		t.Fatalf("init: %v\n%s", err, out)
	}
	return dir, bin
}

func installed(bin string) bool {
	_, err := os.Stat(filepath.Join(bin, "govulncheck"))
	return err == nil
}

func TestDoctorFixNeedsApproval(t *testing.T) {
	dir, bin := fixProject(t)
	out, err := execute(t, "", "doctor", "--dir", dir)
	if exitCode(err) != ExitOK || !strings.Contains(out, "seniorkit doctor --fix (runs `go install golang.org/x/vuln/cmd/govulncheck@latest`)") {
		t.Fatalf("plain doctor: exit %d\n%s", exitCode(err), out)
	}
	// Not a terminal and no --yes: show the plan, install nothing.
	out, err = execute(t, "", "doctor", "--dir", dir, "--fix")
	if exitCode(err) != ExitPending || !strings.Contains(out, "nothing was installed") || installed(bin) {
		t.Fatalf("non-interactive --fix: exit %d, installed %v\n%s", exitCode(err), installed(bin), out)
	}
	// Interactive and declined.
	orig := isInteractive
	t.Cleanup(func() { isInteractive = orig })
	isInteractive = func(io.Reader, io.Writer) bool { return true }
	out, err = execute(t, "n\n", "doctor", "--dir", dir, "--fix")
	if exitCode(err) != ExitOK || !strings.Contains(out, "Install govulncheck with `go install golang.org/x/vuln/cmd/govulncheck@latest`? [y/N]") || installed(bin) {
		t.Fatalf("declined: exit %d, installed %v\n%s", exitCode(err), installed(bin), out)
	}
	// Interactive and approved.
	out, err = execute(t, "y\n", "doctor", "--dir", dir, "--fix")
	if exitCode(err) != ExitOK || !strings.Contains(out, "Installed govulncheck.") || !installed(bin) {
		t.Fatalf("approved: exit %d, installed %v\n%s", exitCode(err), installed(bin), out)
	}
	if !strings.Contains(out, "ok    tool:govulncheck") {
		t.Fatalf("the report after the install shows govulncheck as ok:\n%s", out)
	}
}

func TestDoctorFixYesJSON(t *testing.T) {
	dir, bin := fixProject(t)
	var stdout strings.Builder
	root := NewRoot()
	root.SetIn(strings.NewReader(""))
	root.SetOut(&stdout)
	root.SetErr(io.Discard) // install output goes to stderr
	root.SetArgs([]string{"doctor", "--dir", dir, "--fix", "--yes", "--json"})
	if err := root.Execute(); err != nil {
		t.Fatalf("exit %d\n%s", exitCode(err), stdout.String())
	}
	schemaData, err := os.ReadFile("../../../schemas/doctor-output.v1.json")
	if err != nil {
		t.Fatal(err)
	}
	schemaDoc, err := jsonschema.UnmarshalJSON(bytes.NewReader(schemaData))
	if err != nil {
		t.Fatal(err)
	}
	c := jsonschema.NewCompiler()
	if err := c.AddResource("doctor.json", schemaDoc); err != nil {
		t.Fatal(err)
	}
	sch, err := c.Compile("doctor.json")
	if err != nil {
		t.Fatal(err)
	}
	inst, err := jsonschema.UnmarshalJSON(strings.NewReader(stdout.String()))
	if err != nil {
		t.Fatal(err)
	}
	if err := sch.Validate(inst); err != nil {
		t.Fatalf("--fix --json violates the schema: %v", err)
	}
	var doc struct {
		Installs []struct {
			Tool, Status string
			Command      []string
		}
	}
	if err := json.Unmarshal([]byte(stdout.String()), &doc); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, stdout.String())
	}
	if len(doc.Installs) != 1 || doc.Installs[0].Tool != "govulncheck" || doc.Installs[0].Status != "installed" || !installed(bin) {
		t.Fatalf("installs = %+v", doc.Installs)
	}
	// Nothing left to install, and --tool for a tool that is fine says so.
	out, err := execute(t, "", "doctor", "--dir", dir, "--fix", "--yes", "--tool", "govulncheck")
	if err != nil || !strings.Contains(out, "Nothing to install for govulncheck") {
		t.Fatalf("second run: %v\n%s", err, out)
	}
}

func TestDoctorFixFlagsNeedFix(t *testing.T) {
	if _, err := execute(t, "", "doctor", "--dir", t.TempDir(), "--yes"); exitCode(err) != ExitFailure {
		t.Fatalf("--yes without --fix: %v", err)
	}
}
