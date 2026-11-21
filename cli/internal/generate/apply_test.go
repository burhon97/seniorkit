package generate

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/burhon97/senior-kit/cli/internal/merge"
)

func goProject(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module x\n\ngo 1.27\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func applyAll(t *testing.T, dir string) []string {
	t.Helper()
	plan, err := Build(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	written, err := plan.Apply(func(FilePlan) bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	return written
}

// A block the user deletes stays deleted on later runs, because the state
// file remembers SeniorKit wrote it.
func TestDeletedBlockStaysDeleted(t *testing.T) {
	dir := goProject(t)
	want := []string{"CLAUDE.md", "AGENTS.md", ".claude/settings.json", ".claude/agents/developer.md", ".claude/agents/code-reviewer.md", ".claude/agents/security-reviewer.md", ".claude/agents/test-writer.md"}
	if got := applyAll(t, dir); !slices.Equal(got, want) {
		t.Fatalf("first apply wrote %v", got)
	}

	claude := filepath.Join(dir, "CLAUDE.md")
	data, err := os.ReadFile(claude)
	if err != nil {
		t.Fatal(err)
	}
	security := regexp.MustCompile(`(?s)\n<!-- seniorkit:begin id=security .*?<!-- seniorkit:end id=security -->\n`)
	if !security.Match(data) {
		t.Fatal("security block not found")
	}
	if err := os.WriteFile(claude, security.ReplaceAll(data, nil), 0o644); err != nil {
		t.Fatal(err)
	}

	plan, err := Build(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if plan.Pending() {
		t.Fatalf("deleted block would be re-created: %+v", plan.Files[0].Changes)
	}
	if !slices.Contains(plan.Files[0].Changes, merge.Change{ID: "security", Action: merge.KeptDeleted}) {
		t.Fatalf("changes %+v", plan.Files[0].Changes)
	}
}

func TestApplyOnlyApprovedFilesAndConflicts(t *testing.T) {
	dir := goProject(t)
	plan, err := Build(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	written, err := plan.Apply(func(f FilePlan) bool { return f.Path == "AGENTS.md" })
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(written, []string{"AGENTS.md"}) {
		t.Fatalf("wrote %v", written)
	}
	if _, err := os.Stat(filepath.Join(dir, "CLAUDE.md")); err == nil {
		t.Fatal("unapproved file written")
	}

	// Hand-edit a block, then change nothing: the edit is reported, not lost.
	agents := filepath.Join(dir, "AGENTS.md")
	data, _ := os.ReadFile(agents)
	edited := regexp.MustCompile(`- Test: .*`).ReplaceAll(data, []byte("- Test: `make test`"))
	if err := os.WriteFile(agents, edited, 0o644); err != nil {
		t.Fatal(err)
	}
	plan, err = Build(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if got := plan.Conflicts(); !slices.Equal(got, []string{"AGENTS.md: commands"}) {
		t.Fatalf("conflicts %v", got)
	}
	if plan.Files[1].Status != StatusUnchanged {
		t.Fatalf("AGENTS.md status %s", plan.Files[1].Status)
	}
}

func TestEmptyExistingFileIsMergedNotCreated(t *testing.T) {
	dir := goProject(t)
	if err := os.WriteFile(filepath.Join(dir, "CLAUDE.md"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	plan, err := Build(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if plan.Files[0].Status != StatusUpdate {
		t.Fatalf("status %s, want update", plan.Files[0].Status)
	}
}

// Removing the whole .claude/ directory is a reset: even update rebuilds it.
func TestRemovedClaudeDirIsRecreated(t *testing.T) {
	dir := goProject(t)
	first := applyAll(t, dir)
	if err := os.RemoveAll(filepath.Join(dir, ".claude")); err != nil {
		t.Fatal(err)
	}
	got := applyAll(t, dir)
	var want []string
	for _, p := range first {
		if strings.HasPrefix(p, ".claude/") {
			want = append(want, p)
		}
	}
	if !slices.Equal(got, want) {
		t.Fatalf("rewrote %v, want %v", got, want)
	}
}

// The hooks file is never left deleted: without it nothing blocks secrets
// or failing commits, so update and init both restore it.
func TestDeletedSettingsAreRestored(t *testing.T) {
	dir := goProject(t)
	applyAll(t, dir)
	settings := ".claude/settings.json"
	if err := os.Remove(filepath.Join(dir, settings)); err != nil {
		t.Fatal(err)
	}
	if got := applyAll(t, dir); !slices.Equal(got, []string{settings}) {
		t.Fatalf("update wrote %v, want [%s]", got, settings)
	}
}

// A committed `.claude -> elsewhere` symlink must not take writes out of the
// project: the files behind it are skipped, with the reason.
func TestSymlinkedToolDirIsNotWrittenThrough(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges on Windows")
	}
	dir := goProject(t)
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(dir, ".claude")); err != nil {
		t.Fatal(err)
	}
	plan, err := Build(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range plan.Files {
		if strings.HasPrefix(f.Path, ".claude/") && (f.Status != StatusSkipped || !strings.Contains(f.Reason, "symlink")) {
			t.Errorf("%s: status %s (%q), want skipped", f.Path, f.Status, f.Reason)
		}
	}
	if _, err := plan.Apply(func(FilePlan) bool { return true }); err != nil {
		t.Fatal(err)
	}
	if left, _ := os.ReadDir(outside); len(left) != 0 {
		t.Fatalf("wrote outside the project: %v", left)
	}
	// Even a plan that slipped past the check cannot write through the link.
	fp := newPlan(dir, ".claude/settings.json")
	fp.Status, fp.After = StatusCreate, []byte("{}")
	if err := fp.write(); err == nil {
		t.Fatal("write through a symlink that leaves the project succeeded")
	}
	fp.Status = StatusDelete
	victim := filepath.Join(outside, "settings.json")
	if err := os.WriteFile(victim, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := fp.write(); err == nil {
		t.Fatal("delete through a symlink that leaves the project succeeded")
	}
	if _, err := os.Stat(victim); err != nil {
		t.Fatalf("file outside the project was deleted: %v", err)
	}
}

// A state file from someone else's repository cannot name files outside
// the project for SeniorKit to delete.
func TestStatePathOutsideProjectIsRejected(t *testing.T) {
	parent := t.TempDir()
	dir := filepath.Join(parent, "proj")
	if err := os.MkdirAll(filepath.Join(dir, ".seniorkit"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module x\n\ngo 1.27\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	victim := filepath.Join(parent, "victim.md")
	if err := os.WriteFile(victim, []byte("mine\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte("mine\n"))
	st := `{"schemaVersion":1,"files":{".claude/agents/../../../victim.md":{"hash":"` + hex.EncodeToString(sum[:]) + `"}}}`
	if err := os.WriteFile(filepath.Join(dir, ".seniorkit", "state.json"), []byte(st), 0o600); err != nil {
		t.Fatal(err)
	}
	if plan, err := Build(dir, Options{}); err == nil {
		_, _ = plan.Apply(func(FilePlan) bool { return true })
		t.Error("Build accepted a state path outside the project")
	}
	if _, err := os.Stat(victim); err != nil {
		t.Fatalf("file outside the project was deleted: %v", err)
	}
}
