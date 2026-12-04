package command

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// agentProject sets up a Go project with SeniorKit and returns its root and
// a reviewed agent file outside it.
// runAgent is execute with the returned error's text appended to the output.
func runAgent(t *testing.T, args ...string) (string, error) {
	t.Helper()
	out, err := execute(t, "", args...)
	if err != nil {
		out += err.Error()
	}
	return out, err
}

func agentProject(t *testing.T) (dir, agent string) {
	t.Helper()
	dir = t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module x\n\ngo 1.27\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := execute(t, "", "init", "--yes", "--dir", dir); err != nil {
		t.Fatalf("init: %v\n%s", err, out)
	}
	agent = filepath.Join(t.TempDir(), "agent.md")
	md := "---\nname: x\ndescription: Payments expert.\ntools: Read\nhooks: bad\n---\nYou review payments.\n"
	if err := os.WriteFile(agent, []byte(md), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir, agent
}

func TestAgentAddCustom(t *testing.T) {
	dir, agent := agentProject(t)
	if out, err := runAgent(t, "agent", "add", agent, "--as", "payments-expert", "--dir", dir); exitCode(err) != ExitFailure || !strings.Contains(out, "--custom") {
		t.Fatalf("non-member without --custom: exit %d\n%s", exitCode(err), out)
	}
	if out, err := runAgent(t, "agent", "add", agent, "--as", "developer", "--custom", "--dir", dir); exitCode(err) != ExitFailure || !strings.Contains(out, "without --custom") {
		t.Fatalf("member with --custom: exit %d\n%s", exitCode(err), out)
	}
	if out, err := runAgent(t, "agent", "add", agent, "--as", "payments-expert", "--custom", "--dir", dir); err != nil {
		t.Fatalf("add: %v\n%s", err, out)
	}
	got, err := os.ReadFile(filepath.Join(dir, ".claude/agents/payments-expert.md"))
	if err != nil || !strings.Contains(string(got), "name: payments-expert") || strings.Contains(string(got), "hooks") || strings.Contains(string(got), "skills:") {
		t.Fatalf("agent file (%v):\n%s", err, got)
	}
	// A custom agent is always the user's: it is not overwritten silently.
	if _, err := runAgent(t, "agent", "add", agent, "--as", "payments-expert", "--custom", "--dir", dir); exitCode(err) != ExitFailure {
		t.Fatalf("overwrite without --replace: exit %d", exitCode(err))
	}
	if out, err := runAgent(t, "agent", "add", agent, "--as", "payments-expert", "--custom", "--replace", "--dir", dir); err != nil {
		t.Fatalf("replace: %v\n%s", err, out)
	}
	out, err := runAgent(t, "agent", "list", "--json", "--dir", dir)
	if err != nil || !strings.Contains(out, `"name": "payments-expert"`) || !strings.Contains(out, `"agent": "custom"`) || !strings.Contains(out, `"agent": "builtin"`) {
		t.Fatalf("list: %v\n%s", err, out)
	}
}

func TestAgentRemove(t *testing.T) {
	dir, agent := agentProject(t)
	if out, err := runAgent(t, "agent", "add", agent, "--as", "payments-expert", "--custom", "--dir", dir); err != nil {
		t.Fatalf("add: %v\n%s", err, out)
	}
	custom := filepath.Join(dir, ".claude/agents/payments-expert.md")
	if out, err := runAgent(t, "agent", "remove", "payments-expert", "--dir", dir); exitCode(err) != ExitPending || !strings.Contains(out, "Would delete") {
		t.Fatalf("unconfirmed: exit %d\n%s", exitCode(err), out)
	}
	if out, err := runAgent(t, "agent", "remove", "payments-expert", "--dry-run", "--dir", dir); err != nil || !strings.Contains(out, "Would delete") {
		t.Fatalf("dry run: %v\n%s", err, out)
	}
	if _, err := os.Stat(custom); err != nil {
		t.Fatal("deleted without --yes")
	}
	if out, err := runAgent(t, "agent", "remove", "payments-expert", "--yes", "--dir", dir); err != nil {
		t.Fatalf("remove: %v\n%s", err, out)
	}
	if _, err := os.Stat(custom); !os.IsNotExist(err) {
		t.Fatal("custom agent not deleted")
	}
	if _, err := runAgent(t, "agent", "remove", "payments-expert", "--yes", "--dir", dir); exitCode(err) != ExitFailure {
		t.Fatalf("missing agent: exit %d", exitCode(err))
	}
	if _, err := runAgent(t, "agent", "remove", "../x", "--yes", "--dir", dir); exitCode(err) != ExitFailure {
		t.Fatalf("bad name: exit %d", exitCode(err))
	}

	// A team member made the user's own, then removed, stays removed.
	member := filepath.Join(dir, ".claude/agents/developer.md")
	for _, args := range [][]string{
		{"agent", "add", agent, "--as", "developer"},
		{"update", "--yes"},
		{"agent", "remove", "developer", "--yes"},
		{"update", "--yes"},
	} {
		if out, err := execute(t, "", append(args, "--dir", dir)...); err != nil {
			t.Fatalf("%v: %v\n%s", args, err, out)
		}
	}
	if _, err := os.Stat(member); !os.IsNotExist(err) {
		t.Fatal("update wrote the removed team member again")
	}
	out, err := runAgent(t, "agent", "list", "--dir", dir)
	if err != nil || !strings.Contains(out, "none") {
		t.Fatalf("list after remove: %v\n%s", err, out)
	}
	if out, err := execute(t, "", "init", "--yes", "--reset-block", ".claude/agents/developer.md", "--dir", dir); err != nil {
		t.Fatalf("reset: %v\n%s", err, out)
	}
	if _, err := os.Stat(member); err != nil {
		t.Fatal("--reset-block did not bring the built-in agent back")
	}
}

// Additions in .seniorkit/agents/<member>.md go into the member's built-in
// agent for every host, and the agent stays SeniorKit's: update keeps it
// current instead of leaving it alone as the user's.
func TestAgentAdditions(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module x\n\ngo 1.27\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := runAgent(t, "init", "--yes", "--agent", "both", "--dir", dir); err != nil {
		t.Fatalf("init: %v\n%s", err, out)
	}
	add := filepath.Join(dir, ".seniorkit/agents/developer.md")
	if err := os.MkdirAll(filepath.Dir(add), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(add, []byte("- Money is stored in integer cents. Check CLAUDE.md and run /seniorkit:business when a rule is unclear.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := runAgent(t, "update", "--yes", "--dir", dir); err != nil {
		t.Fatalf("update: %v\n%s", err, out)
	}
	claude, _ := os.ReadFile(filepath.Join(dir, ".claude/agents/developer.md"))
	codex, _ := os.ReadFile(filepath.Join(dir, ".codex/agents/developer.toml"))
	if !strings.Contains(string(claude), "## Project additions") || !strings.Contains(string(claude), "integer cents. Check CLAUDE.md and run /seniorkit:business") {
		t.Fatalf("Claude agent without the additions:\n%s", claude)
	}
	if !strings.Contains(string(codex), "integer cents. Check AGENTS.md and run $seniorkit-business") || !strings.HasPrefix(string(codex), "# SeniorKit's built-in agent") {
		t.Fatalf("Codex agent without the additions in Codex wording:\n%s", codex)
	}
	out, err := runAgent(t, "agent", "list", "--json", "--dir", dir)
	if err != nil || !strings.Contains(out, `"additions": ".seniorkit/agents/developer.md"`) || strings.Contains(out, `"agent": "own"`) {
		t.Fatalf("list: %v\n%s", err, out)
	}

	// Removing the additions gives back the plain built-in agent.
	if err := os.Remove(add); err != nil {
		t.Fatal(err)
	}
	if out, err := runAgent(t, "update", "--yes", "--dir", dir); err != nil {
		t.Fatalf("update: %v\n%s", err, out)
	}
	if claude, _ := os.ReadFile(filepath.Join(dir, ".claude/agents/developer.md")); strings.Contains(string(claude), "Project additions") {
		t.Fatal("additions kept after the file was removed")
	}

	// A file with frontmatter is refused with a clear message.
	if err := os.WriteFile(add, []byte("---\nname: x\n---\nrule\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := runAgent(t, "update", "--yes", "--dir", dir); err == nil || !strings.Contains(out, "frontmatter") {
		t.Fatalf("frontmatter accepted: %v\n%s", err, out)
	}
}
