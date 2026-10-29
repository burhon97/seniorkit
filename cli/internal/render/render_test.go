package render

import (
	"strings"
	"testing"

	"github.com/burhon97/senior-kit/cli/internal/model"
	"github.com/burhon97/senior-kit/cli/internal/pack"
)

func TestBlocksGroupsBySectionAndSkipsEmpty(t *testing.T) {
	p := &pack.Pack{ID: "a", Rules: []pack.Rule{
		{ID: "a.testing.one", Section: "testing", Text: "Write tests."},
		{ID: "a.security.one", Section: "security", Text: "Validate input."},
		{ID: "a.security.two", Section: "security", Text: "No secrets."},
	}}
	m, err := model.New([]*pack.Pack{p})
	if err != nil {
		t.Fatal(err)
	}
	tgt := Targets[0]
	blocks, err := Blocks(tgt, m.Select([]string{"a"}, nil, tgt.Name), model.Data{})
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, b := range blocks {
		ids = append(ids, b.ID)
	}
	if got := strings.Join(ids, ","); got != "intro,security,testing" {
		t.Fatalf("blocks %s", got)
	}
	want := "## Security\n\n- Validate input.\n- No secrets.\n"
	if blocks[1].Body != want {
		t.Fatalf("security body:\n%q\nwant\n%q", blocks[1].Body, want)
	}
}

func TestHashIsStableAndContentSensitive(t *testing.T) {
	a, b := Hash("x\n"), Hash("x\n")
	if a != b || len(a) != 12 {
		t.Fatalf("unstable or wrong length: %s %s", a, b)
	}
	if Hash("x\n") == Hash("y\n") {
		t.Fatal("hash ignores content")
	}
}
