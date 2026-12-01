package host

import "testing"

func TestHostOf(t *testing.T) {
	cases := map[string]string{
		"/opt/homebrew/bin/claude --resume": Claude,
		"claude":                            Claude,
		"node /usr/local/lib/node_modules/@anthropic-ai/claude-code/cli.js": Claude,
		"/Applications/Claude.app/Contents/MacOS/Claude":                    Claude,
		"codex":                               Codex,
		"/usr/local/bin/codex exec --json hi": Codex,
		"node /usr/lib/node_modules/@openai/codex/bin/codex.js": Codex,
		"codex.exe": Codex,
		`C:\Users\me\AppData\Roaming\npm\claude.exe`: Claude,
		"node /home/me/bin/codex.js":                 Codex,
		"/bin/zsh -l":                                "",
		"vim claude.md":                              "",
		"git commit -m codex":                        "",
		"node server.js":                             "",
	}
	for args, want := range cases {
		if got := hostOf(args); got != want {
			t.Errorf("%q: got %q, want %q", args, got, want)
		}
	}
}

func TestDetect(t *testing.T) {
	table := func(m map[int]proc) func() map[int]proc { return func() map[int]proc { return m } }
	noEnv := func(string) string { return "" }
	// seniorkit <- zsh <- codex <- claude: the nearest wins.
	nested := table(map[int]proc{10: {ppid: 9, args: "/bin/zsh -c seniorkit init"}, 9: {ppid: 8, args: "codex"}, 8: {ppid: 1, args: "claude"}})
	if d := detect(10, nested, noEnv); d.Host != Codex {
		t.Errorf("nested: %+v", d)
	}
	plain := table(map[int]proc{10: {ppid: 9, args: "-zsh"}, 9: {ppid: 1, args: "login"}})
	if d := detect(10, plain, noEnv); d.Host != "" {
		t.Errorf("terminal: %+v", d)
	}
	env := func(k string) string {
		if k == "CODEX_SANDBOX" {
			return "seatbelt"
		}
		return ""
	}
	if d := detect(10, plain, env); d.Host != Codex {
		t.Errorf("codex env: %+v", d)
	}
	claudeEnv := func(k string) string {
		if k == "CLAUDECODE" {
			return "1"
		}
		return ""
	}
	if d := detect(10, func() map[int]proc { return nil }, claudeEnv); d.Host != Claude {
		t.Errorf("claude env: %+v", d)
	}
	// Codex started from Claude Code inherits CLAUDECODE: Codex still wins.
	bothEnv := func(k string) string {
		switch k {
		case "CLAUDECODE":
			return "1"
		case "CODEX_THREAD_ID":
			return "t1"
		}
		return ""
	}
	if d := detect(10, func() map[int]proc { return nil }, bothEnv); d.Host != Codex {
		t.Errorf("codex in claude env: %+v", d)
	}
	// A cycle in a broken table ends.
	loop := table(map[int]proc{10: {ppid: 11, args: "sh"}, 11: {ppid: 10, args: "sh"}})
	if d := detect(10, loop, noEnv); d.Host != "" {
		t.Errorf("loop: %+v", d)
	}
}

func TestDetectHere(t *testing.T) {
	t.Logf("%+v", Detect())
}

func TestParse(t *testing.T) {
	for in, want := range map[string]int{"claude": 1, "codex": 1, "both": 2, "codex,claude": 2, "gpt": 0, "": 0} {
		got, ok := Parse(in)
		if len(got) != want || ok != (want > 0) {
			t.Errorf("%q: %v %v", in, got, ok)
		}
	}
	if got, _ := Parse("codex,claude"); got[0] != Claude {
		t.Errorf("order: %v", got)
	}
}
