package hook

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"
	"testing"

	"github.com/burhon97/seniorkit/cli/internal/settings"
)

func codexPayload(t *testing.T, root, tool string, command any) *Input {
	t.Helper()
	data, err := json.Marshal(map[string]any{
		"cwd": root, "hook_event_name": "PreToolUse", "tool_name": tool,
		"tool_input": map[string]any{"command": command},
	})
	if err != nil {
		t.Fatal(err)
	}
	in, err := ParseInput(strings.NewReader(string(data)))
	if err != nil {
		t.Fatal(err)
	}
	return in
}

// Codex sends file changes as apply_patch and commands as Bash, sometimes
// as an argv array; secrets in either are blocked.
func TestSecretScanCodex(t *testing.T) {
	root := t.TempDir()
	t.Setenv("CLAUDE_PROJECT_DIR", "")
	cases := []struct {
		name, tool string
		command    any
		block      string // "" allows
	}{
		{"added file", ApplyPatch, "*** Begin Patch\n*** Add File: cfg/aws.go\n+package cfg\n+\n+const k = \"" + awsKey + "\"\n*** End Patch\n", "cfg/aws.go:3"},
		{"updated file", ApplyPatch, "*** Begin Patch\n*** Update File: main.go\n@@ func main\n-\told()\n+\tkey := \"" + stripeKey + "\"\n*** End Patch", "main.go"},
		{"moved file", ApplyPatch, "*** Begin Patch\n*** Update File: a.go\n*** Move to: b.go\n@@\n+x := \"" + slackTok + "\"\n*** End Patch", "b.go"},
		{"removed line only", ApplyPatch, "*** Begin Patch\n*** Update File: main.go\n@@\n-k := \"" + awsKey + "\"\n+k := os.Getenv(\"K\")\n*** End Patch", ""},
		{"clean patch", ApplyPatch, "*** Begin Patch\n*** Add File: a.txt\n+hello\n*** Delete File: b.txt\n*** End Patch", ""},
		{"argv command", "exec_command", []string{"bash", "-lc", "echo " + awsKey + " > k.txt"}, "command"},
		{"string command", "Bash", "curl -H 'Authorization: Bearer " + stripeKey + "' x", "command"},
		{"clean command", "shell", []string{"ls", "-la"}, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			res := SecretScan(context.Background(), codexPayload(t, root, c.tool, c.command))
			switch {
			case c.block == "" && res.Blocked:
				t.Errorf("blocked: %s", res.Reason)
			case c.block != "" && (!res.Blocked || !strings.Contains(res.Reason, c.block)):
				t.Errorf("want a block naming %q, got %+v", c.block, res)
			}
		})
	}
}

func TestCommandText(t *testing.T) {
	for raw, want := range map[string]string{
		`"git commit -m x"`:                       "git commit -m x",
		`["bash","-lc","git commit -m x"]`:        "git commit -m x",
		`["git","commit","-m","x"]`:               "git commit -m x",
		`["bash","-c","git commit -m x","bash"]`:  "git commit -m x",
		`["/bin/sh","-e","-c","git commit -m x"]`: "git commit -m x",
		`["git","-c","alias.x=commit","x"]`:       "git -c alias.x=commit x",
		`["env","bash","-c","git commit -m x"]`:   "env bash -c 'git commit -m x'",
		`["xargs","sh","-c","echo 'a b'"]`:        `xargs sh -c 'echo '\''a b'\'''`,
		`42`:                                      "",
		``:                                        "",
	} {
		if got := commandText(json.RawMessage(raw)); got != want {
			t.Errorf("%s: got %q, want %q", raw, got, want)
		}
	}
	// A script passed on by another program is still read as a script.
	for _, argv := range [][]string{
		{"env", "bash", "-c", "git commit -am wip"},
		{"/usr/bin/env", "sh", "-c", "git add . && git commit -am wip"},
		{"timeout", "60", "bash", "-lc", "git commit -am wip"},
	} {
		in := codexPayload(t, t.TempDir(), "exec_command", argv)
		if c, ok := ParseCommit(in.ToolInput.Command); !ok || !c.All {
			t.Errorf("%q: commit not seen in %q", argv, in.ToolInput.Command)
		}
	}
	// Codex's shell tools count as Bash, so the commit checks run.
	in := codexPayload(t, t.TempDir(), "exec_command", []string{"bash", "-lc", "git commit -am wip"})
	if in.ToolName != "Bash" || in.ToolInput.Command != "git commit -am wip" {
		t.Errorf("%+v", in)
	}
}

// Every tool name ParseInput treats as a Codex command, or as a file change,
// must be selected by the matchers written to .codex/hooks.json; otherwise
// Codex never runs the hook for it.
func TestCodexMatchersCoverParsedTools(t *testing.T) {
	groups := settings.DesiredCodex()
	selects := func(g settings.Group, tool string) bool {
		return regexp.MustCompile(g.Matcher).MatchString(tool)
	}
	scan, commands := groups[0], groups[1]
	shell := []string{"Bash"}
	for name := range codexShellTools {
		shell = append(shell, name)
	}
	for _, name := range shell {
		if !selects(scan, name) || !selects(commands, name) {
			t.Errorf("Codex shell tool %q is not matched by %q and %q", name, scan.Matcher, commands.Matcher)
		}
	}
	for _, name := range []string{ApplyPatch, "Write", "Edit"} {
		if !selects(scan, name) {
			t.Errorf("file change %q is not matched by %q", name, scan.Matcher)
		}
		if selects(commands, name) {
			t.Errorf("file change %q runs the commit and dependency hooks", name)
		}
	}
	for _, name := range []string{"spawn_agent", "view_image", "mcp__x__Bash", "Bashful"} {
		if selects(scan, name) || selects(commands, name) {
			t.Errorf("unrelated tool %q is matched", name)
		}
	}
}
