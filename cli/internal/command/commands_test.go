package command

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/burhon97/senior-kit/cli/internal/buildinfo"
	"github.com/burhon97/senior-kit/cli/internal/hook"
)

func execute(t *testing.T, stdin string, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	root := NewRoot()
	root.SetIn(strings.NewReader(stdin))
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs(args)
	err := root.Execute()
	return out.String(), err
}

func exitCode(err error) int {
	var ee *ExitError
	if errors.As(err, &ee) {
		return ee.Code
	}
	if err != nil {
		return ExitFailure
	}
	return ExitOK
}

func TestHookCommandExitCodes(t *testing.T) {
	dir := filepath.ToSlash(t.TempDir()) // a JSON string: no backslashes
	key := "AKIA" + "Q3ZJ7W2KXN4RT5PL"
	blocked := `{"cwd": "` + dir + `", "tool_name": "Write", "tool_input": {"file_path": "` + dir + `/a.ts", "content": "k = '` + key + `'"}}`
	out, err := execute(t, blocked, "hook", "secret-scan")
	if exitCode(err) != ExitBlock || !strings.Contains(out, "a.ts:1: AWS access key ID") {
		t.Fatalf("exit %d\n%s", exitCode(err), out)
	}
	out, err = execute(t, "nope", "hook", "pre-commit")
	if exitCode(err) != ExitOK || !strings.Contains(out, "warning: pre-commit skipped") {
		t.Fatalf("malformed: exit %d\n%s", exitCode(err), out)
	}
	ls := `{"cwd": "` + dir + `", "tool_name": "Bash", "tool_input": {"command": "ls"}}`
	for _, name := range []string{"pre-commit", "dep-audit"} {
		if out, err := execute(t, ls, "hook", name); exitCode(err) != ExitOK || out != "" {
			t.Fatalf("%s on ls: exit %d %q", name, exitCode(err), out)
		}
	}
}

func TestRunHookRecoversPanics(t *testing.T) {
	var out bytes.Buffer
	cmd := NewRoot()
	cmd.SetErr(&out)
	cmd.SetContext(context.Background())
	err := runHook(cmd, ExitBlock, func(context.Context) hook.Result { panic("boom") })
	if err != nil || !strings.Contains(out.String(), "hook failed internally, action allowed: boom") {
		t.Fatalf("err=%v out=%q", err, out.String())
	}
}

func TestUpdateRequiresState(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module x\n\ngo 1.27\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := execute(t, "", "update", "--dir", dir)
	if exitCode(err) != ExitFailure || !strings.Contains(err.Error(), "run `seniorkit init` first") {
		t.Fatalf("got %v", err)
	}
	if _, err := execute(t, "", "init", "--dir", dir, "--yes"); err != nil {
		t.Fatal(err)
	}
	out, err := execute(t, "", "update", "--dir", dir)
	if err != nil || !strings.Contains(out, "Stack unchanged") || !strings.Contains(out, "Up to date.") {
		t.Fatalf("got %v\n%s", err, out)
	}
	out, err = execute(t, "", "update", "--dir", dir, "--json")
	if err != nil || !strings.Contains(out, `"since"`) {
		t.Fatalf("json: %v\n%s", err, out)
	}
}

func TestDoctorCommand(t *testing.T) {
	out, err := execute(t, "", "doctor", "--dir", t.TempDir())
	if exitCode(err) != ExitFailure || !strings.Contains(out, "Not healthy") {
		t.Fatalf("exit %d\n%s", exitCode(err), out)
	}
	out, err = execute(t, "", "doctor", "--dir", t.TempDir(), "--json")
	if exitCode(err) != ExitFailure || !strings.Contains(out, `"healthy": false`) {
		t.Fatalf("json: exit %d\n%s", exitCode(err), out)
	}
}

func TestVersionMinVersion(t *testing.T) {
	orig := buildinfo.Version
	t.Cleanup(func() { buildinfo.Version = orig })
	buildinfo.Version = "v0.1.0"
	if _, err := execute(t, "", "version", "--min-version", "0.1.0"); err != nil {
		t.Fatal(err)
	}
	_, err := execute(t, "", "version", "--min-version", "0.3.0")
	if exitCode(err) != ExitFailure || !strings.Contains(err.Error(), "older than the required 0.3.0") {
		t.Fatalf("got %v", err)
	}
}
