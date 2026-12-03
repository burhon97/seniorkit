package command

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/burhon97/senior-kit/cli/internal/host"
)

// The tests run inside whatever tool the developer uses; fix what detection
// sees. Tests that need another answer use withHost.
func init() {
	detectHost = func() host.Detection { return host.Detection{Why: "test"} }
	installedHosts = func() []string { return nil }
}

func withHost(t *testing.T, h string) {
	t.Helper()
	orig := detectHost
	detectHost = func() host.Detection { return host.Detection{Host: h, Why: "started by " + host.Name(h)} }
	t.Cleanup(func() { detectHost = orig })
}

func goProject(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module x\n\ngo 1.27\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func runInit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	t.Setenv(host.EnvOverride, "")
	var out bytes.Buffer
	root := NewRoot()
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs(append([]string{"init", "--yes", "--dir", dir}, args...))
	if err := root.Execute(); err != nil {
		t.Fatalf("init: %v\n%s", err, out.String())
	}
	return out.String()
}

func exists(dir, rel string) bool {
	_, err := os.Stat(filepath.Join(dir, rel))
	return err == nil
}

func hostsInState(t *testing.T, dir string) []string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, ".seniorkit/state.json"))
	if err != nil {
		t.Fatal(err)
	}
	var st struct{ Hosts []string }
	if err := json.Unmarshal(data, &st); err != nil {
		t.Fatal(err)
	}
	return st.Hosts
}

// Started from Codex, init writes the Codex files and no Claude Code ones.
func TestInitInCodex(t *testing.T) {
	withHost(t, host.Codex)
	dir := goProject(t)
	out := runInit(t, dir)
	if !strings.Contains(out, "Setting up for Codex (started by Codex)") {
		t.Errorf("output:\n%s", out)
	}
	// Codex users type $seniorkit-skills; /seniorkit:skills is Claude Code's.
	if !strings.Contains(out, "$seniorkit-skills searches") || strings.Contains(out, "/seniorkit:skills") {
		t.Errorf("skills command not named for Codex:\n%s", out)
	}
	for _, f := range []string{"AGENTS.md", ".codex/hooks.json"} {
		if !exists(dir, f) {
			t.Errorf("%s missing", f)
		}
	}
	for _, f := range []string{"CLAUDE.md", ".claude"} {
		if exists(dir, f) {
			t.Errorf("%s written for a Codex project", f)
		}
	}
	// The built-in agents become Codex agents; skills come only from the web.
	for _, f := range []string{".codex/agents/developer.toml", ".codex/agents/test-writer.toml"} {
		if !exists(dir, f) {
			t.Errorf("%s missing", f)
		}
	}
	if exists(dir, ".agents/skills") {
		t.Error(".agents/skills written by init")
	}
	if got := hostsInState(t, dir); len(got) != 1 || got[0] != host.Codex {
		t.Errorf("state hosts %v", got)
	}
}

// A project set up for Claude Code keeps it when Codex runs init, and the
// next run from a plain terminal keeps both.
func TestInitAddsCodexToClaudeProject(t *testing.T) {
	dir := goProject(t)
	withHost(t, host.Claude)
	runInit(t, dir)
	if !exists(dir, ".claude/settings.json") || exists(dir, ".codex") {
		t.Fatal("Claude Code setup")
	}
	withHost(t, host.Codex)
	out := runInit(t, dir)
	if !strings.Contains(out, "Claude Code and Codex") || !exists(dir, ".codex/hooks.json") || !exists(dir, ".claude/settings.json") {
		t.Fatalf("both:\n%s", out)
	}
	withHost(t, "")
	out = runInit(t, dir)
	if !strings.Contains(out, "the project is set up for Claude Code and Codex") {
		t.Errorf("terminal:\n%s", out)
	}
	// --agent replaces the choice: the project is set up for Claude Code only.
	runInit(t, dir, "--agent", "claude")
	if got := hostsInState(t, dir); len(got) != 1 || got[0] != host.Claude || !exists(dir, ".claude/settings.json") {
		t.Errorf("--agent claude: hosts %v", got)
	}
	// The Codex hooks file held only SeniorKit's hooks, so it is gone.
	if exists(dir, ".codex/hooks.json") {
		t.Error("--agent claude must remove the Codex hooks")
	}
}

// From a plain terminal in a new project, the installed tool decides.
func TestInitPicksInstalledTool(t *testing.T) {
	orig := installedHosts
	installedHosts = func() []string { return []string{host.Codex} }
	t.Cleanup(func() { installedHosts = orig })
	dir := goProject(t)
	out := runInit(t, dir)
	if !strings.Contains(out, "Setting up for Codex (Codex installed)") || exists(dir, "CLAUDE.md") {
		t.Errorf("output:\n%s", out)
	}
}

func TestInitRejectsUnknownAgent(t *testing.T) {
	root := NewRoot()
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs([]string{"init", "--dir", goProject(t), "--agent", "gpt"})
	if err := root.Execute(); err == nil || !strings.Contains(err.Error(), "want claude, codex, or both") {
		t.Fatalf("got %v", err)
	}
}

func TestSetupInstallsCodexSkills(t *testing.T) {
	home := t.TempDir()
	run := func() string {
		var out bytes.Buffer
		root := NewRoot()
		root.SetOut(&out)
		root.SetErr(&out)
		root.SetArgs([]string{"setup", "--agent", "codex", "--home", home})
		if err := root.Execute(); err != nil {
			t.Fatalf("setup: %v\n%s", err, out.String())
		}
		return out.String()
	}
	if out := run(); !strings.Contains(out, "Installed") {
		t.Fatalf("first run:\n%s", out)
	}
	skill, err := os.ReadFile(filepath.Join(home, ".agents/skills/seniorkit-init/SKILL.md"))
	if err != nil || !strings.HasPrefix(string(skill), "---\nname: seniorkit-init\n") {
		t.Fatalf("skill: %v\n%.200s", err, skill)
	}
	if out := run(); !strings.Contains(out, "up to date") {
		t.Errorf("second run:\n%s", out)
	}
}

func TestChooseRunAgent(t *testing.T) {
	dir := goProject(t)
	pick := func(flag string) string {
		t.Helper()
		a, err := chooseRunAgent(dir, flag)
		if err != nil {
			t.Fatal(err)
		}
		return a.Name()
	}
	if got := pick(""); got != host.Claude {
		t.Errorf("no state: %s", got)
	}
	withHost(t, host.Codex)
	runInit(t, dir)
	if got := pick(""); got != host.Codex {
		t.Errorf("Codex project: %s", got)
	}
	runInit(t, dir, "--agent", "both")
	if got := pick(""); got != host.Codex {
		t.Errorf("both, in Codex: %s", got)
	}
	withHost(t, "")
	if got := pick(""); got != host.Claude {
		t.Errorf("both, from a terminal: %s", got)
	}
	if got := pick("codex"); got != host.Codex {
		t.Errorf("--agent codex: %s", got)
	}
	if _, err := chooseRunAgent(dir, "both"); err == nil {
		t.Error("--agent both must be refused for a run")
	}
}

func TestRunModelFlags(t *testing.T) {
	dir := goProject(t)
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"--model", "gpt9"}, "unknown --model"},
		{[]string{"--approve-model", "3"}, "use a task id"},
		{[]string{"--approve-model", "T-3", "--skip", "T-3"}, "two model answers"},
		{[]string{"--max", "-1"}, "--max must be"},
	} {
		_, err := execute(t, "", append([]string{"run", "-C", dir}, c.args...)...)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%v: %v, want %q", c.args, err, c.want)
		}
	}
}
