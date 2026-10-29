package diff

import (
	"strings"
	"testing"
)

func TestUnified(t *testing.T) {
	if got := Unified("x", []byte("a\n"), []byte("a\n"), false); got != "" {
		t.Fatalf("equal contents produced diff %q", got)
	}
	d := Unified("CLAUDE.md", []byte("a\nb\n"), []byte("a\nc\n"), false)
	for _, want := range []string{"--- a/CLAUDE.md", "+++ b/CLAUDE.md", "-b", "+c"} {
		if !strings.Contains(d, want) {
			t.Errorf("diff missing %q:\n%s", want, d)
		}
	}
	if strings.Contains(d, "\x1b[") {
		t.Fatal("color codes without color")
	}
	if d := Unified("new.md", nil, []byte("x\n"), false); !strings.Contains(d, "--- /dev/null") {
		t.Fatalf("new file diff:\n%s", d)
	}
	if d := Unified("x", []byte("a\n"), []byte("b\n"), true); !strings.Contains(d, "\x1b[32m+b") {
		t.Fatalf("no color:\n%q", d)
	}
}
