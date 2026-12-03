package command

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/burhon97/senior-kit/cli/internal/host"
)

// In Codex's sandbox .codex/ is read-only: init writes nothing and names the
// terminal command that sets up Codex alone, since a bare `seniorkit init`
// in a terminal sets up every installed tool.
func TestInitInReadOnlyCodexSandbox(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs POSIX permissions and a non-root user")
	}
	withHost(t, host.Codex)
	t.Setenv(host.EnvOverride, "")
	dir := goProject(t)
	ro := filepath.Join(dir, ".codex")
	if err := os.Mkdir(ro, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(ro, 0o755) }) //nolint:gosec // G302: restore so TempDir cleanup can remove it

	var out bytes.Buffer
	root := NewRoot()
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs([]string{"init", "--yes", "--dir", dir})
	err := root.Execute()
	if err == nil {
		t.Fatalf("init succeeded in a read-only .codex/:\n%s", out.String())
	}
	if !strings.Contains(err.Error(), "seniorkit init --yes --agent codex") {
		t.Errorf("error does not name the terminal command: %v", err)
	}
	if exists(dir, "AGENTS.md") {
		t.Error("AGENTS.md written although .codex/ is read-only")
	}
}

func TestAgentFlagAndSkillsCommand(t *testing.T) {
	cases := []struct {
		hosts       []string
		flag, skill string
	}{
		{[]string{host.Codex}, "codex", "$seniorkit-skills"},
		{[]string{host.Claude}, "claude", "/seniorkit:skills"},
		{[]string{host.Claude, host.Codex}, "both", "/seniorkit:skills (Codex: $seniorkit-skills)"},
		{nil, "claude", "/seniorkit:skills"},
	}
	for _, c := range cases {
		if got := agentFlag(c.hosts); got != c.flag {
			t.Errorf("agentFlag(%v) = %q, want %q", c.hosts, got, c.flag)
		}
		if got := skillsCommand(c.hosts); got != c.skill {
			t.Errorf("skillsCommand(%v) = %q, want %q", c.hosts, got, c.skill)
		}
	}
}
