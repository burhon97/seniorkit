package settings

import (
	"testing"

	"github.com/burhon97/senior-kit/cli/internal/merge"
)

// FuzzMerge feeds arbitrary .claude/settings.json content to the JSON merge.
// It either refuses or produces settings whose re-merge is a no-op.
func FuzzMerge(f *testing.F) {
	for _, s := range []string{
		`{}`, ``, `[]`, `{"hooks":{}}`, `{"permissions":{"allow":["Bash(ls)"]},"hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"x"}]}]}}`,
		`{"hooks":{"PreToolUse":"nope"}}`, `{"a":1,"a":2}`, `{"hooks":{"PreToolUse":[{"hooks":[{"command":"seniorkit hook secret-scan"}]}]}}`,
	} {
		f.Add(s)
	}
	groups := Desired()
	f.Fuzz(func(t *testing.T, existing string) {
		out, _, err := Merge([]byte(existing), groups, Options{})
		if err != nil {
			return
		}
		again, action, err := Merge(out, groups, Options{Written: true})
		if err != nil {
			t.Fatalf("merged output does not parse: %v\n%s", err, out)
		}
		if action != merge.Unchanged || string(again) != string(out) {
			t.Fatalf("second merge not idempotent (%s)\n%s\n---\n%s", action, out, again)
		}
	})
}
