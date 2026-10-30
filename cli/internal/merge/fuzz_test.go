package merge

import (
	"strings"
	"testing"

	"github.com/burhon97/senior-kit/cli/internal/render"
)

// FuzzMerge feeds arbitrary existing files to the managed-block parser. A
// merge either fails cleanly or keeps the user's text and is idempotent.
func FuzzMerge(f *testing.F) {
	seed := mustMergeF(f, []render.Block{blk("intro", "# T\n"), blk("security", "## S\n\n- x\n")})
	f.Add(seed, "## S\n\n- y\n")
	f.Add("own rule\n\n"+seed+"\nteam notes\n", "## S\n")
	f.Add(strings.ReplaceAll(seed, "\n", "\r\n"), "- z\n")
	f.Add("<!-- seniorkit:begin id=intro hash=000000000000 -->\nno end\n", "x\n")
	f.Add("<!-- seniorkit:end id=intro -->\n", "x\n")
	f.Add("<!-- seniorkit:begin id=a hash=1 -->\n<!-- seniorkit:begin id=b hash=2 -->\n", "x\n")
	f.Add("", "")

	f.Fuzz(func(t *testing.T, existing, body string) {
		blocks := []render.Block{blk("intro", "# T\n"), blk("security", body)}
		r, err := Merge([]byte(existing), blocks, Options{Written: []string{"intro"}})
		if err != nil {
			return
		}
		before, _ := UserText([]byte(existing))
		after, err := UserText(r.Content)
		if err != nil {
			t.Fatalf("merged output does not parse: %v\n%q", err, r.Content)
		}
		// The only allowed change: a final newline so an appended marker
		// starts on its own line (ADR-0003).
		if after != before && (strings.HasSuffix(existing, "\n") || after != before+"\n" && after != before+"\r\n") {
			t.Fatalf("user text changed\nbefore: %q\nafter:  %q", before, after)
		}
		again, err := Merge(r.Content, blocks, Options{Written: []string{"intro", "security"}})
		if err != nil {
			t.Fatalf("merged output does not parse: %v\n%q", err, r.Content)
		}
		if again.Changed() || string(again.Content) != string(r.Content) {
			t.Fatalf("second merge not idempotent (%s)\n%q", actions(again), r.Content)
		}
	})
}

func mustMergeF(f *testing.F, blocks []render.Block) string {
	r, err := Merge(nil, blocks, Options{})
	if err != nil {
		f.Fatal(err)
	}
	return string(r.Content)
}
