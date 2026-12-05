package command

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInitInteractivePromptsPerFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module x\n\ngo 1.27\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	orig := isInteractive
	isInteractive = func(io.Reader, io.Writer) bool { return true }
	t.Cleanup(func() { isInteractive = orig })
	t.Setenv("NO_COLOR", "1")

	var out bytes.Buffer
	root := NewRoot()
	root.SetIn(strings.NewReader("y\nn\n")) // accept CLAUDE.md, decline AGENTS.md, EOF declines the rest
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs([]string{"init", "--dir", dir})
	if err := root.Execute(); err != nil {
		t.Fatalf("execute: %v\n%s", err, out.String())
	}

	if _, err := os.Stat(filepath.Join(dir, "CLAUDE.md")); err != nil {
		t.Fatal("accepted file not written")
	}
	if _, err := os.Stat(filepath.Join(dir, "AGENTS.md")); err == nil {
		t.Fatal("declined file written")
	}
	s := out.String()
	if strings.Count(s, "[y/N]") != 7 || !strings.Contains(s, "Agent team: developer, code-reviewer, security-reviewer, test-writer.") || !strings.Contains(s, "Wrote CLAUDE.md.") {
		t.Fatalf("unexpected output:\n%s", s)
	}
	// The diff for each file is shown before its prompt.
	if strings.Index(s, "+++ b/CLAUDE.md") > strings.Index(s, "Apply changes to CLAUDE.md?") {
		t.Fatal("prompt shown before diff")
	}
}

func TestInitRejectsBadResetSpec(t *testing.T) {
	root := NewRoot()
	root.SetOut(io.Discard)
	root.SetErr(io.Discard)
	root.SetArgs([]string{"init", "--dir", t.TempDir(), "--reset-block", "CLAUDE.md"})
	err := root.Execute()
	if err == nil || !strings.Contains(err.Error(), "FILE:BLOCK") {
		t.Fatalf("got %v", err)
	}
}

// A managed block the user deleted stays deleted on update, and
// --reset-block FILE:ID writes it again.
func TestResetBlockRestoresDeletedBlock(t *testing.T) {
	dir := goProject(t)
	runInit(t, dir)
	path := filepath.Join(dir, "CLAUDE.md")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	full := string(data)
	begin := strings.Index(full, "<!-- seniorkit:begin id=security ")
	endMarker := "<!-- seniorkit:end id=security -->\n"
	end := strings.Index(full, endMarker)
	if begin < 0 || end < begin {
		t.Fatalf("no security block in CLAUDE.md:\n%s", full)
	}
	if err := os.WriteFile(path, []byte(full[:begin]+full[end+len(endMarker):]), 0o644); err != nil {
		t.Fatal(err)
	}

	runInit(t, dir)
	if data, _ := os.ReadFile(path); strings.Contains(string(data), "id=security ") {
		t.Fatal("update re-created the block the user deleted")
	}

	out := runInit(t, dir, "--reset-block", "CLAUDE.md:security")
	data, _ = os.ReadFile(path)
	if !strings.Contains(string(data), "<!-- seniorkit:begin id=security ") {
		t.Fatalf("--reset-block CLAUDE.md:security did not restore the block:\n%s", out)
	}
	if strings.Contains(out, "Up to date") {
		t.Fatalf("reported up to date:\n%s", out)
	}
	runInit(t, dir)
	if after, _ := os.ReadFile(path); string(after) != string(data) {
		t.Fatal("the restored block did not stay")
	}
}
