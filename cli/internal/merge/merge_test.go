package merge

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/burhon97/seniorkit/cli/internal/render"
)

func blk(id, body string) render.Block { return render.Block{ID: id, Body: body} }

func actions(r Result) string {
	var s []string
	for _, c := range r.Changes {
		s = append(s, c.ID+":"+string(c.Action))
	}
	return strings.Join(s, " ")
}

func mustMerge(t *testing.T, existing []byte, blocks []render.Block, opts Options) Result {
	t.Helper()
	r, err := Merge(existing, blocks, opts)
	if err != nil {
		t.Fatalf("Merge: %v", err)
	}
	return r
}

func TestCreateNewFile(t *testing.T) {
	r := mustMerge(t, nil, []render.Block{blk("intro", "# T\n"), blk("security", "## S\n\n- x\n")}, Options{})
	want := "<!-- seniorkit:begin id=intro hash=" + render.Hash("# T\n") + " -->\n# T\n<!-- seniorkit:end id=intro -->\n" +
		"\n<!-- seniorkit:begin id=security hash=" + render.Hash("## S\n\n- x\n") + " -->\n## S\n\n- x\n<!-- seniorkit:end id=security -->\n"
	if string(r.Content) != want {
		t.Fatalf("got\n%s\nwant\n%s", r.Content, want)
	}
	if actions(r) != "intro:create security:create" || !r.Changed() {
		t.Fatalf("actions %s", actions(r))
	}
}

func TestActions(t *testing.T) {
	v1 := []render.Block{blk("intro", "# T\n"), blk("stack", "## Stack\n\n- a\n"), blk("security", "## S\n\n- x\n")}
	base := mustMerge(t, nil, v1, Options{}).Content
	withUser := []byte("My own rule at the top.\n\n" + string(base) + "\n## Team notes\n\nKeep this.\n")

	t.Run("unchanged is a no-op", func(t *testing.T) {
		r := mustMerge(t, withUser, v1, Options{})
		if string(r.Content) != string(withUser) || r.Changed() {
			t.Fatalf("not a no-op: %s\n%s", actions(r), r.Content)
		}
	})

	t.Run("update, remove, create in canonical position", func(t *testing.T) {
		v2 := []render.Block{blk("intro", "# T\n"), blk("stack", "## Stack\n\n- a\n- b\n"), blk("commands", "## Commands\n\n- go test\n")}
		r := mustMerge(t, withUser, v2, Options{})
		if got := actions(r); got != "intro:unchanged stack:update commands:create security:remove" {
			t.Fatalf("actions %s", got)
		}
		s := string(r.Content)
		if !strings.Contains(s, "- a\n- b\n") || strings.Contains(s, "## S\n") {
			t.Fatalf("content:\n%s", s)
		}
		if strings.Index(s, "id=commands") < strings.Index(s, "id=stack") {
			t.Fatal("commands should follow stack")
		}
		assertUserTextKept(t, withUser, r.Content)
		if strings.Contains(s, "\n\n\n") {
			t.Fatalf("removal left a double blank line:\n%s", s)
		}
	})

	t.Run("hand-edited block is a conflict and kept", func(t *testing.T) {
		edited := []byte(strings.Replace(string(withUser), "- x\n", "- x (but we allow it in scripts/)\n", 1))
		v2 := []render.Block{blk("intro", "# T\n"), blk("stack", "## Stack\n\n- a\n"), blk("security", "## S\n\n- x\n- y\n")}
		r := mustMerge(t, edited, v2, Options{})
		if got := r.Conflicts(); !slices.Equal(got, []string{"security"}) {
			t.Fatalf("conflicts %v (%s)", got, actions(r))
		}
		if !strings.Contains(string(r.Content), "but we allow it in scripts/") {
			t.Fatal("hand edit lost")
		}

		t.Run("reset overwrites it", func(t *testing.T) {
			r := mustMerge(t, edited, v2, Options{Reset: []string{"security"}})
			if strings.Contains(string(r.Content), "but we allow") || !strings.Contains(string(r.Content), "- y\n") {
				t.Fatalf("reset failed:\n%s", r.Content)
			}
		})
	})

	t.Run("hand-edited block no longer wanted is kept", func(t *testing.T) {
		edited := []byte(strings.Replace(string(withUser), "- x\n", "- x!\n", 1))
		r := mustMerge(t, edited, v1[:2], Options{})
		if got := actions(r); got != "intro:unchanged stack:unchanged security:conflict" {
			t.Fatalf("actions %s", got)
		}
	})

	t.Run("user-deleted block is not re-created", func(t *testing.T) {
		segs, err := parse(string(withUser))
		if err != nil {
			t.Fatal(err)
		}
		var b strings.Builder
		for _, s := range segs {
			if s.blk != nil && s.blk.id == "security" {
				continue
			}
			b.WriteString(s.String())
		}
		written := []string{"intro", "stack", "security"}
		r := mustMerge(t, []byte(b.String()), v1, Options{Written: written})
		if got := actions(r); got != "intro:unchanged stack:unchanged security:kept-deleted" || r.Changed() {
			t.Fatalf("actions %s", got)
		}

		t.Run("reset puts it back in place", func(t *testing.T) {
			r := mustMerge(t, []byte(b.String()), v1, Options{Written: written, Reset: []string{"security"}})
			if got := actions(r); got != "intro:unchanged stack:unchanged security:create" {
				t.Fatalf("actions %s", got)
			}
			if string(r.Content) != string(withUser) {
				t.Fatalf("restored file differs:\n%s\nwant\n%s", r.Content, withUser)
			}
		})
	})
}

func TestExistingFileWithoutMarkers(t *testing.T) {
	user := "# Our CLAUDE.md\n\n- Use tabs.\n- Ask before refactoring." // no trailing newline
	r := mustMerge(t, []byte(user), []render.Block{blk("intro", "# T\n"), blk("security", "## S\n")}, Options{})
	s := string(r.Content)
	if !strings.HasPrefix(s, user+"\n") {
		t.Fatalf("user content not kept as prefix:\n%s", s)
	}
	if strings.Index(s, "id=intro") > strings.Index(s, "id=security") {
		t.Fatal("blocks out of order")
	}
	again := mustMerge(t, r.Content, []render.Block{blk("intro", "# T\n"), blk("security", "## S\n")}, Options{})
	if again.Changed() || string(again.Content) != s {
		t.Fatal("second merge not idempotent")
	}
}

func TestCRLFFileKeepsLineEndings(t *testing.T) {
	lf := mustMerge(t, nil, []render.Block{blk("intro", "# T\n"), blk("stack", "- a\n")}, Options{}).Content
	crlf := []byte("Notes\r\n\r\n" + strings.ReplaceAll(string(lf), "\n", "\r\n"))

	r := mustMerge(t, crlf, []render.Block{blk("intro", "# T\n"), blk("stack", "- a\n")}, Options{})
	if r.Changed() {
		t.Fatalf("CRLF copy of an unchanged file reported changes: %s", actions(r))
	}
	r = mustMerge(t, crlf, []render.Block{blk("intro", "# T\n"), blk("stack", "- a\n- b\n")}, Options{})
	if strings.Contains(strings.ReplaceAll(string(r.Content), "\r\n", ""), "\n") {
		t.Fatalf("mixed line endings:\n%q", r.Content)
	}
}

func TestMalformedMarkers(t *testing.T) {
	h := render.Hash("x\n")
	tests := map[string]string{
		"unterminated":  "<!-- seniorkit:begin id=a hash=" + h + " -->\nx\n",
		"stray end":     "x\n<!-- seniorkit:end id=a -->\n",
		"mismatched":    "<!-- seniorkit:begin id=a hash=" + h + " -->\nx\n<!-- seniorkit:end id=b -->\n",
		"nested":        "<!-- seniorkit:begin id=a hash=" + h + " -->\n<!-- seniorkit:begin id=b hash=" + h + " -->\n",
		"duplicate":     strings.Repeat("<!-- seniorkit:begin id=a hash="+h+" -->\nx\n<!-- seniorkit:end id=a -->\n", 2),
		"corrupt begin": "<!-- seniorkit:begin id=a -->\nx\n<!-- seniorkit:end id=a -->\n",
	}
	for name, content := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := Merge([]byte(content), []render.Block{blk("a", "x\n")}, Options{}); err == nil {
				t.Fatal("expected error")
			}
		})
	}
}

func assertUserTextKept(t *testing.T, before, after []byte) {
	t.Helper()
	b, err := UserText(before)
	if err != nil {
		t.Fatal(err)
	}
	a, err := UserText(after)
	if err != nil {
		t.Fatal(err)
	}
	if a != b {
		t.Fatalf("user text changed\nbefore: %q\nafter:  %q", b, a)
	}
}

func TestRejectsBodiesThatWouldNotParse(t *testing.T) {
	for _, body := range []string{"no newline", "x\n<!-- seniorkit:end id=intro -->\n"} {
		if _, err := Merge([]byte("own\n"), []render.Block{blk("intro", body)}, Options{}); err == nil {
			t.Errorf("accepted body %q", body)
		}
	}
}

// A body with \r (CRLF or bare) is written with \n, so the next merge sees
// the same block and changes nothing.
func TestBodyLineEndingsNormalized(t *testing.T) {
	for _, existing := range []string{"own\n", "own\r\n", "own"} {
		blocks := []render.Block{blk("intro", "a\r\nb\rc\n")}
		r := mustMerge(t, []byte(existing), blocks, Options{})
		again := mustMerge(t, r.Content, blocks, Options{Written: []string{"intro"}})
		if again.Changed() || string(again.Content) != string(r.Content) {
			t.Fatalf("%q: second merge changed it (%s)\n%q", existing, actions(again), r.Content)
		}
		if strings.Contains(strings.ReplaceAll(string(r.Content), "\r\n", "\n"), "\r") {
			t.Fatalf("%q: bare CR written: %q", existing, r.Content)
		}
	}
}

// TestAppendEndsUnterminatedLastLine pins the one change SeniorKit makes to
// user text: a file without a final newline gets one, so the appended begin
// marker starts on its own line.
func TestAppendEndsUnterminatedLastLine(t *testing.T) {
	r := mustMerge(t, []byte("own rule"), []render.Block{blk("intro", "# T\n")}, Options{})
	if !strings.HasPrefix(string(r.Content), "own rule\n\n<!-- seniorkit:begin id=intro ") {
		t.Fatalf("got %q", r.Content)
	}
	assertUserTextKept(t, []byte("own rule\n"), r.Content)
}

// TestPropertyUserTextPreserved is SC7: for random documents mixing user text
// and managed blocks, any merge leaves the text outside markers byte-identical
// and a second merge with the same blocks is a no-op.
func TestPropertyUserTextPreserved(t *testing.T) {
	ids := []string{"intro", "stack", "commands", "architecture", "security", "testing"}
	words := []string{"use", "tabs", "never", "deploy", "fridays", "<!-- a normal comment -->", "`code`", "# Heading", "-", ""}
	rng := rand.New(rand.NewPCG(42, 7))

	randText := func() string {
		var b strings.Builder
		for range rng.IntN(4) {
			n := rng.IntN(5)
			for i := range n {
				if i > 0 {
					b.WriteString(" ")
				}
				b.WriteString(words[rng.IntN(len(words))])
			}
			b.WriteString("\n")
		}
		return b.String()
	}
	randBlocks := func(version int) []render.Block {
		var out []render.Block
		for _, id := range ids {
			if rng.IntN(3) == 0 {
				continue
			}
			out = append(out, blk(id, fmt.Sprintf("## %s\n\n- rule v%d %d\n", id, version, rng.IntN(3))))
		}
		return out
	}

	for i := range 200 {
		// Build a document: generated blocks interleaved with user text.
		created := mustMerge(t, nil, randBlocks(1), Options{}).Content
		segs, err := parse(string(created))
		if err != nil {
			t.Fatal(err)
		}
		var doc strings.Builder
		doc.WriteString(randText())
		for _, s := range segs {
			doc.WriteString(s.String())
			doc.WriteString(randText())
			// Occasionally hand-edit a block body to force a conflict.
			if s.blk != nil && rng.IntN(5) == 0 {
				d := doc.String()
				d = strings.Replace(d, "- rule v1", "- edited rule v1", 1)
				doc.Reset()
				doc.WriteString(d)
			}
		}
		before := []byte(doc.String())

		next := randBlocks(2)
		r, err := Merge(before, next, Options{})
		if err != nil {
			t.Fatalf("case %d: %v\n%s", i, err, before)
		}
		assertUserTextKept(t, before, r.Content)

		again, err := Merge(r.Content, next, Options{})
		if err != nil {
			t.Fatalf("case %d second merge: %v", i, err)
		}
		if again.Changed() || string(again.Content) != string(r.Content) {
			t.Fatalf("case %d: second merge not idempotent (%s)\n%s", i, actions(again), r.Content)
		}
	}
}
