package generate

import (
	"os"
	"path/filepath"
	"regexp"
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
	want := []string{"CLAUDE.md", "AGENTS.md", ".claude/settings.json",
		".claude/agents/developer.md", ".claude/agents/code-reviewer.md", ".claude/agents/security-reviewer.md", ".claude/agents/test-writer.md",
		".claude/agents/qa-engineer.md", ".claude/skills/senior-engineering/SKILL.md", ".claude/skills/root-cause-debugging/SKILL.md",
		".claude/skills/design-decisions/SKILL.md", ".claude/skills/stack-discovery/SKILL.md", ".claude/skills/code-review-standard/SKILL.md",
		".claude/skills/go-errors-observability/SKILL.md", ".claude/skills/go-concurrency/SKILL.md",
		".claude/skills/go-testing/SKILL.md", ".claude/skills/go-security/SKILL.md"}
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

func applyWith(t *testing.T, dir string, opts Options) []string {
	t.Helper()
	plan, err := Build(dir, opts)
	if err != nil {
		t.Fatal(err)
	}
	written, err := plan.Apply(func(FilePlan) bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	return written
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

// One deleted file stays deleted on update, and init restores it.
func TestInitRestoresDeletedFile(t *testing.T) {
	dir := goProject(t)
	applyAll(t, dir)
	agent := ".claude/agents/developer.md"
	if err := os.Remove(filepath.Join(dir, agent)); err != nil {
		t.Fatal(err)
	}
	if got := applyAll(t, dir); len(got) != 0 {
		t.Fatalf("update re-created %v", got)
	}
	if got := applyWith(t, dir, Options{RestoreMissing: true}); !slices.Equal(got, []string{agent}) {
		t.Fatalf("init wrote %v, want [%s]", got, agent)
	}
}
