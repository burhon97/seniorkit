package generate

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Next.js 15.5+ only has its route types after build, dev, or `next typegen`,
// so the typecheck command runs typegen first; older versions lack typegen.
func TestNextTypegenBeforeTypecheck(t *testing.T) {
	tests := []struct {
		next string
		want bool
	}{
		{"16.4.4", true}, {"^15.5.0", true}, {"~15.10.1", true}, {">=16", true}, {"latest", true}, {"canary", true},
		{"15.4.2", false}, {"^14.2.0", false}, {"13.5.6", false},
	}
	for _, tt := range tests {
		t.Run(tt.next, func(t *testing.T) {
			dir := t.TempDir()
			pkg := `{"dependencies": {"next": "` + tt.next + `", "next-auth": "16.0.0", "react": "19.0.0"},
  "devDependencies": {"typescript": "5.9.3"}}`
			if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte(pkg), 0o644); err != nil {
				t.Fatal(err)
			}
			plan, err := Build(dir, Options{})
			if err != nil {
				t.Fatal(err)
			}
			var claude string
			for _, f := range plan.Files {
				if f.Path == "CLAUDE.md" {
					claude = string(f.After)
				}
			}
			cmd := "Typecheck: `npx --no-install next typegen && npx --no-install tsc --noEmit`"
			if got := strings.Contains(claude, cmd); got != tt.want {
				t.Errorf("next %s: typegen in typecheck = %v, want %v\n%s", tt.next, got, tt.want, claude)
			}
			if !tt.want && !strings.Contains(claude, "Typecheck: `npx --no-install tsc --noEmit`") {
				t.Errorf("next %s: plain typecheck missing\n%s", tt.next, claude)
			}
		})
	}
}
