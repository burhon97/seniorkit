package hook

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// FuzzParseInput feeds arbitrary stdin to the hook payload parser.
func FuzzParseInput(f *testing.F) {
	files, _ := filepath.Glob("testdata/payloads/*.json")
	for _, p := range files {
		if data, err := os.ReadFile(p); err == nil {
			f.Add(data)
		}
	}
	f.Add([]byte(`{"tool_name":"Bash","tool_input":{"command":"git commit -am x"}}`))
	f.Add([]byte(`{"tool_name":""}`))
	f.Add([]byte(`{`))
	f.Fuzz(func(t *testing.T, data []byte) {
		in, err := ParseInput(bytes.NewReader(data))
		if err != nil {
			return
		}
		if in.ToolName == "" {
			t.Fatal("accepted a payload without tool_name")
		}
	})
}

// FuzzParseCommit feeds arbitrary command lines to the git-commit detector.
func FuzzParseCommit(f *testing.F) {
	for _, s := range []string{
		"git commit -m x", "git add . && git commit -am 'x'", "echo git commit",
		`git -C repo commit --all -m "a; b"`, "git add a.go b.go; git commit", "'", `"`, "\\",
		`sh -c 'git commit -m "x"'`, `bash -lc "eval 'git add . && git commit'"`, "{ sudo -u a git commit -m x b.go; }", "git commit -m",
	} {
		f.Add(s)
	}
	f.Fuzz(func(_ *testing.T, cmd string) {
		ParseCommit(cmd)
	})
}
