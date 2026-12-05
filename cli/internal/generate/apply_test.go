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

	"github.com/burhon97/seniorkit/cli/internal/host"
	"github.com/burhon97/seniorkit/cli/internal/merge"
	"github.com/burhon97/seniorkit/cli/internal/state"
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

func removeHook(t *testing.T, dir, name string) {
	t.Helper()
	p := filepath.Join(dir, ".claude", "settings.json")
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	re := regexp.MustCompile(`,\s*\{\s*"type": "command",\s*"command": "seniorkit hook ` + name + `",\s*"timeout": \d+\s*\}`)
	out := re.ReplaceAll(data, nil)
	if string(out) == string(data) {
		t.Fatalf("hook %s not found in:\n%s", name, data)
	}
	if err := os.WriteFile(p, out, 0o600); err != nil {
		t.Fatal(err)
	}
}

// A hook the user removes from settings.json stays removed on later runs;
// --reset-block FILE puts it back.
func TestRemovedHookStaysRemoved(t *testing.T) {
	dir := goProject(t)
	applyAll(t, dir)
	removeHook(t, dir, "dep-audit")
	plan, err := Build(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if plan.Pending() {
		t.Fatalf("the removed hook would be added back: %+v", plan.Files)
	}
	plan, err = Build(dir, Options{Reset: map[string][]string{".claude/settings.json": {WholeFileID}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := plan.Apply(func(FilePlan) bool { return true }); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(filepath.Join(dir, ".claude", "settings.json")); !strings.Contains(string(data), "dep-audit") {
		t.Fatalf("--reset-block did not restore the hook:\n%s", data)
	}
}

// A --reset-block that names nothing SeniorKit manages is an error, not
// "Up to date".
func TestResetBlockMustNameSomething(t *testing.T) {
	dir := goProject(t)
	applyAll(t, dir)
	for spec, want := range map[string]string{
		"CLAUDE.md:nope":             `no block "nope"`,
		"garbage":                    "does not manage",
		".claude/settings.json:nope": "generated whole",
	} {
		file, block, ok := strings.Cut(spec, ":")
		if !ok {
			block = WholeFileID
		}
		_, err := Build(dir, Options{Reset: map[string][]string{file: {block}}})
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("--reset-block %s: err = %v, want %q", spec, err, want)
		}
	}
	for file, block := range map[string]string{"CLAUDE.md": "security", ".claude/agents/developer.md": WholeFileID, ".claude/settings.json": WholeFileID} {
		if _, err := Build(dir, Options{Reset: map[string][]string{file: {block}}}); err != nil {
			t.Errorf("--reset-block %s:%s: %v", file, block, err)
		}
	}
}

// Dropping a tool deletes its files and the folders left empty.
func TestDroppedToolLeavesNoEmptyFolders(t *testing.T) {
	dir := goProject(t)
	for _, agent := range []string{"both", "claude"} {
		hs, _ := host.Parse(agent)
		plan, err := Build(dir, Options{Hosts: hs})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := plan.Apply(func(FilePlan) bool { return true }); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, ".codex")); !os.IsNotExist(err) {
		left, _ := os.ReadDir(filepath.Join(dir, ".codex"))
		t.Fatalf(".codex was left behind: %v (%v)", left, err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".claude", "agents", "developer.md")); err != nil {
		t.Fatal(err)
	}
}

// Every built-in agent inherits the session's model. Skills installed from
// the web and recorded for a member in team.json are listed in its agent:
// core ones preloaded, on-demand ones named in its prompt.
func TestAgentsListTheirSkills(t *testing.T) {
	dir := goProject(t)
	for _, s := range []string{"golang-testing", "golang-security", "golang-troubleshooting"} {
		p := filepath.Join(dir, ".claude", "skills", s, "SKILL.md")
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("---\nname: "+s+"\ndescription: x\n---\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(dir, ".seniorkit"), 0o750); err != nil {
		t.Fatal(err)
	}
	// not-installed and ../escape are dropped: not there, or not a skill name.
	team := `{"schemaVersion":1,
	  "skills":{"test-writer":["golang-testing","not-installed","../escape","golang-testing"],"security-reviewer":["golang-security"]},
	  "onDemand":{"test-writer":["golang-troubleshooting","golang-testing","not-installed"],"developer":["golang-troubleshooting"]}}`
	if err := os.WriteFile(filepath.Join(dir, ".seniorkit", "team.json"), []byte(team), 0o600); err != nil {
		t.Fatal(err)
	}
	applyAll(t, dir)
	read := func(name string) string {
		data, err := os.ReadFile(filepath.Join(dir, ".claude", "agents", name+".md"))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	front := func(s string) string { f, _, _ := strings.Cut(strings.TrimPrefix(s, "---\n"), "\n---\n"); return f }
	tw := read("test-writer")
	if f := front(tw); !strings.HasSuffix(f, "model: inherit\nskills:\n  - golang-testing") || strings.Contains(f, "not-installed") || strings.Contains(f, "escape") {
		t.Errorf("test-writer frontmatter:\n%s", f)
	}
	if !strings.Contains(tw, "Your skills are `golang-testing`:") || !strings.Contains(tw, "when the task touches their topic: `golang-troubleshooting`.") {
		t.Error("test-writer does not name its core and on-demand skills in the prompt")
	}
	dev := read("developer")
	if f := front(dev); !strings.HasSuffix(f, "model: inherit") || strings.Contains(f, "skills:") {
		t.Errorf("developer frontmatter:\n%s", f)
	}
	if !strings.Contains(dev, "when the task touches their topic: `golang-troubleshooting`.") {
		t.Error("developer does not name its on-demand skill")
	}
	// SeniorKit writes no skills itself: only the three placed above exist.
	if entries, _ := os.ReadDir(filepath.Join(dir, ".claude", "skills")); len(entries) != 3 {
		t.Errorf("skills in the project: %d, want the 3 installed by the test", len(entries))
	}
	// The agents stay SeniorKit's: nothing is pending afterwards.
	if plan, err := Build(dir, Options{}); err != nil || plan.Pending() {
		t.Fatalf("pending after apply: %v", err)
	}
	// A broken mapping is an error, not silently ignored.
	if err := os.WriteFile(filepath.Join(dir, ".seniorkit", "team.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Build(dir, Options{}); err == nil || !strings.Contains(err.Error(), "team.json") {
		t.Fatalf("broken team.json: %v", err)
	}
}

func skillDirs(t *testing.T, dir string) []string {
	t.Helper()
	entries, _ := os.ReadDir(filepath.Join(dir, ".claude", "skills"))
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return out
}

func buildApply(t *testing.T, dir string, opts Options) *Plan {
	t.Helper()
	plan, err := Build(dir, opts)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := plan.Apply(func(FilePlan) bool { return true }); err != nil {
		t.Fatal(err)
	}
	if err := plan.SaveStack(); err != nil {
		t.Fatal(err)
	}
	return plan
}

// SeniorKit's fallback skills are installed only when asked for, the choice
// is remembered, and a skill found on the web for the same topic comes first.
func TestFallbackSkills(t *testing.T) {
	dir := goProject(t)
	plan := buildApply(t, dir, Options{})
	if got := skillDirs(t, dir); len(got) != 0 {
		t.Fatalf("skills installed without being asked for: %v", got)
	}
	// The plan still says which fallbacks exist and who would load them.
	i := slices.IndexFunc(plan.Bundled, func(b BundledSkill) bool { return b.Name == "golang-testing" })
	if i < 0 || plan.Bundled[i].Selected || !slices.Contains(plan.Bundled[i].Core, "test-writer") || !slices.Contains(plan.Bundled[i].Core, "developer") {
		t.Fatalf("bundled: %+v", plan.Bundled)
	}
	if slices.ContainsFunc(plan.Bundled, func(b BundledSkill) bool { return b.Name == "golang-http-api" || b.Name == "frontend-security" }) {
		t.Errorf("a plain Go module is offered skills for HTTP or the frontend: %+v", plan.Bundled)
	}

	// Two by name.
	buildApply(t, dir, Options{Bundled: "golang-testing, golang-security"})
	if got := skillDirs(t, dir); !slices.Equal(got, []string{"golang-security", "golang-testing"}) {
		t.Fatalf("installed %v", got)
	}
	for _, f := range []string{"golang-testing/LICENSE", "golang-testing/SOURCE.txt"} {
		if _, err := os.Stat(filepath.Join(dir, ".claude", "skills", filepath.FromSlash(f))); err != nil {
			t.Errorf("a fallback skill comes with its license and source: %v", err)
		}
	}
	agent := func(name string) string {
		data, _ := os.ReadFile(filepath.Join(dir, ".claude", "agents", name+".md"))
		return string(data)
	}
	if a := agent("test-writer"); !strings.Contains(a, "model: inherit\nskills:\n  - golang-testing\n---") {
		t.Errorf("test-writer does not preload its fallback skill:\n%.300s", a)
	}
	// The choice is remembered: a later run without the flag changes nothing.
	if plan, err := Build(dir, Options{}); err != nil || plan.Pending() {
		t.Fatalf("pending without the flag: %v", err)
	}

	// A skill from the web recorded for the member leads; the fallback follows.
	web := filepath.Join(dir, ".claude", "skills", "go-table-tests", "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(web), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(web, []byte("---\nname: go-table-tests\ndescription: x\n---\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".seniorkit", "team.json"), []byte(`{"schemaVersion":1,"skills":{"test-writer":["go-table-tests"]}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	buildApply(t, dir, Options{})
	if a := agent("test-writer"); !strings.Contains(a, "skills:\n  - go-table-tests\n  - golang-testing\n---") {
		t.Errorf("web skill first, then the fallback:\n%.300s", a)
	}

	// Dropping a fallback (a better one came from the web) removes its files
	// and leaves the web skill alone; a fallback file the user edited stays.
	edited := filepath.Join(dir, ".claude", "skills", "golang-security", "SKILL.md")
	if err := os.WriteFile(edited, []byte("mine\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	buildApply(t, dir, Options{Bundled: "none"})
	if _, err := os.Stat(filepath.Join(dir, ".claude", "skills", "golang-testing")); !os.IsNotExist(err) {
		t.Errorf("golang-testing was not removed: %v", err)
	}
	if data, _ := os.ReadFile(edited); string(data) != "mine\n" {
		t.Errorf("a fallback file the user edited was touched: %q", data)
	}
	if _, err := os.Stat(web); err != nil {
		t.Errorf("the web skill was removed: %v", err)
	}
	if a := agent("test-writer"); !strings.Contains(a, "skills:\n  - go-table-tests\n---") {
		t.Errorf("test-writer after dropping the fallbacks:\n%.300s", a)
	}

	// all follows the stack; an unknown name is an error that lists the choices.
	buildApply(t, dir, Options{Bundled: "all"})
	if got := skillDirs(t, dir); len(got) < 12 {
		t.Errorf("all installed only %v", got)
	}
	if _, err := Build(dir, Options{Bundled: "golang-nope"}); err == nil || !strings.Contains(err.Error(), "golang-testing") {
		t.Errorf("unknown fallback skill: %v", err)
	}
}

// A folder the plan writes to that is read-only (as Codex's sandbox keeps
// .codex/) stops Apply before any file is written, so the project is never
// left half set up.
func TestApplyWritesNothingWhenAFolderIsReadOnly(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs POSIX permissions and a non-root user")
	}
	dir := goProject(t)
	codex := filepath.Join(dir, ".codex")
	if err := os.Mkdir(codex, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(codex, 0o700) })
	plan, err := Build(dir, Options{Hosts: []string{host.Codex}})
	if err != nil {
		t.Fatal(err)
	}
	written, err := plan.Apply(func(FilePlan) bool { return true })
	if err == nil || !strings.Contains(err.Error(), "nothing was written") {
		t.Fatalf("err = %v", err)
	}
	if len(written) != 0 {
		t.Fatalf("wrote %v", written)
	}
	for _, name := range []string{"AGENTS.md", ".seniorkit"} {
		if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Errorf("%s exists after a failed apply", name)
		}
	}
}

// A write that fails partway through Apply still saves the state of the
// files written before it, so they keep getting updates instead of looking
// like the user's own edits.
func TestApplySavesStateWhenAWriteFails(t *testing.T) {
	dir := goProject(t)
	plan, err := Build(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	var pending []string
	for _, f := range plan.Files {
		if f.Pending() {
			pending = append(pending, f.Path)
		}
	}
	if len(pending) < 3 {
		t.Fatalf("want several files to write, got %v", pending)
	}
	last := pending[len(pending)-1]
	written, err := plan.Apply(func(f FilePlan) bool {
		if f.Path == last { // a non-empty folder in its place: the rename fails
			blocker := filepath.Join(dir, filepath.FromSlash(last), "x")
			if err := os.MkdirAll(blocker, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		return true
	})
	if err == nil {
		t.Fatal("Apply did not fail")
	}
	if !slices.Equal(written, pending[:len(pending)-1]) {
		t.Fatalf("wrote %v, want %v", written, pending[:len(pending)-1])
	}
	st, err := state.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range written {
		if _, ok := st.Files[p]; !ok {
			t.Errorf("%s was written but is not in the state", p)
		}
	}
	if _, ok := st.Files[last]; ok {
		t.Errorf("%s failed but is in the state", last)
	}
}

// Dropping a tool offers to take SeniorKit's hooks out of its settings. A
// declined removal is offered again on the next run, not forgotten with the
// host, so SeniorKit's hooks never stay behind for good.
func TestDeclinedHookRemovalIsOfferedAgain(t *testing.T) {
	dir := goProject(t)
	hosts := func(agent string) []string { hs, _ := host.Parse(agent); return hs }
	plan, err := Build(dir, Options{Hosts: hosts("both")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := plan.Apply(func(FilePlan) bool { return true }); err != nil {
		t.Fatal(err)
	}
	removal := func(p *Plan) bool {
		return slices.ContainsFunc(p.Files, func(f FilePlan) bool { return f.Path == ".codex/hooks.json" && f.Pending() })
	}
	for run := 1; run <= 2; run++ {
		plan, err = Build(dir, Options{Hosts: hosts("claude")})
		if err != nil {
			t.Fatal(err)
		}
		if !removal(plan) {
			t.Fatalf("run %d: removing the Codex hooks is not offered", run)
		}
		if _, err := plan.Apply(func(f FilePlan) bool { return f.Path != ".codex/hooks.json" }); err != nil {
			t.Fatal(err)
		}
		if data, _ := os.ReadFile(filepath.Join(dir, ".codex", "hooks.json")); !strings.Contains(string(data), "seniorkit hook") {
			t.Fatal("declined removal removed the hooks")
		}
	}
	plan, err = Build(dir, Options{Hosts: hosts("claude")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := plan.Apply(func(FilePlan) bool { return true }); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(filepath.Join(dir, ".codex", "hooks.json")); err == nil && strings.Contains(string(data), "seniorkit hook") {
		t.Fatal("accepted removal left the hooks")
	}
	plan, err = Build(dir, Options{Hosts: hosts("claude")})
	if err != nil {
		t.Fatal(err)
	}
	if removal(plan) || plan.Pending() {
		t.Fatalf("still pending after the removal: %+v", plan.Files)
	}
}
