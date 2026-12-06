package codexskills

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "copy plugin/commands into source/")

// source/ must match the plugin's commands, the single source of truth.
func TestSourceIsCurrent(t *testing.T) {
	want := map[string]string{"_conventions.md": "../../../plugin/skills/seniorkit-conventions/SKILL.md"}
	cmds, err := filepath.Glob("../../../plugin/commands/*.md")
	if err != nil || len(cmds) == 0 {
		t.Fatalf("no plugin commands: %v", err)
	}
	for _, c := range cmds {
		want[filepath.Base(c)] = c
	}
	if *update {
		old, _ := filepath.Glob("source/*.md")
		for _, f := range old {
			_ = os.Remove(f)
		}
	}
	for name, from := range want {
		src, err := os.ReadFile(from)
		if err != nil {
			t.Fatal(err)
		}
		dst := filepath.Join("source", name)
		if *update {
			if err := os.WriteFile(dst, src, 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		got, err := os.ReadFile(dst)
		if err != nil || string(got) != string(src) {
			t.Errorf("%s is stale; run: go test ./internal/codexskills -update", dst)
		}
	}
	have, _ := filepath.Glob("source/*.md")
	if len(have) != len(want) {
		t.Errorf("source/ has %d files, the plugin %d; run: go test ./internal/codexskills -update", len(have), len(want))
	}
}

func TestAll(t *testing.T) {
	skills, err := All()
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, s := range skills {
		names[s.Name] = true
		c := string(s.Content)
		if !strings.HasPrefix(c, "---\nname: "+s.Name+"\ndescription: \"") || !strings.Contains(c, Marker) {
			t.Errorf("%s: bad frontmatter or marker:\n%.300s", s.Name, c)
		}
		rest := strings.Replace(c, codexNote, "", 1)
		for cmd := range commands {
			if strings.Contains(rest, "/seniorkit:"+cmd) || strings.Contains(rest, "`seniorkit:"+cmd+"`") {
				t.Errorf("%s still names the Claude Code command %s", s.Name, cmd)
			}
		}
		if strings.Contains(c, "seniorkit-allow-secret") || strings.Contains(c, "seniorkit-begin") {
			t.Errorf("%s rewrote a word that is not a command", s.Name)
		}
		if strings.Contains(c, "allowed-tools") {
			t.Errorf("%s keeps Claude Code's allowed-tools", s.Name)
		}
	}
	for _, n := range []string{"seniorkit-init", "seniorkit-build", "seniorkit-optimize", "seniorkit-run", "seniorkit-business", "seniorkit-conventions"} {
		if !names[n] {
			t.Errorf("missing %s", n)
		}
	}
	init := string(skills[0].Content)
	for _, s := range skills {
		if s.Name == "seniorkit-init" {
			init = string(s.Content)
		}
	}
	if !strings.Contains(init, "Run as `$seniorkit-init [--git-hooks]`") || !strings.Contains(init, "`seniorkit-business` skill") {
		t.Errorf("init wording:\n%.1500s", init)
	}
}

// The plugin commands pre-approve no command whose other options run code
// or send files out (git clone --upload-pack, git ls-remote --upload-pack,
// curl --data-binary @.env): downloads go through seniorkit fetch. Installing
// a skill or agent found on the web is never pre-approved either, so Claude
// Code asks the user before each one. /seniorkit:agent may pre-approve
// `seniorkit agent add`: it installs an agent it drafted with the user, not
// one from the web.
func TestPluginPreapprovesNoRiskyCommands(t *testing.T) {
	cmds, err := filepath.Glob("../../../plugin/commands/*.md")
	if err != nil || len(cmds) == 0 {
		t.Fatalf("plugin commands: %v", err)
	}
	risky := []string{"Bash(curl", "Bash(wget", "Bash(git clone", "Bash(git ls-remote", "Bash(git fetch", "Bash(seniorkit:*)", "Bash(seniorkit skill add", "Bash(seniorkit agent add"}
	for _, p := range cmds {
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		var allowed string
		for _, line := range strings.Split(string(data), "\n") {
			if v, ok := strings.CutPrefix(line, "allowed-tools:"); ok {
				allowed = v
			}
		}
		for _, r := range risky {
			if r == "Bash(seniorkit agent add" && filepath.Base(p) == "agent.md" {
				continue
			}
			if strings.Contains(allowed, r) {
				t.Errorf("%s pre-approves %s…)", filepath.Base(p), r)
			}
		}
	}
}
