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
	blocks, err := Blocks(tgt, m.Select([]string{"a"}, nil, tgt.Name), model.Data{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, b := range blocks {
		ids = append(ids, b.ID)
	}
	if got := strings.Join(ids, ","); got != "intro,communication,engineering,security,testing" {
		t.Fatalf("blocks %s", got)
	}
	want := "## Security\n\n- Validate input.\n- No secrets.\n"
	if blocks[3].Body != want {
		t.Fatalf("security body:\n%q\nwant\n%q", blocks[3].Body, want)
	}
	if !strings.HasPrefix(blocks[2].Body, "## Engineering standard\n\n- Read the code you will change") {
		t.Fatalf("engineering body:\n%s", blocks[2].Body)
	}
	if !strings.HasPrefix(blocks[1].Body, "## Communication\n\n- Keep replies short and clear") {
		t.Fatalf("communication body:\n%s", blocks[1].Body)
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

func TestBlocksListCommandsPerWorkspace(t *testing.T) {
	p := &pack.Pack{ID: "a", Version: "1.0.0", Rules: []pack.Rule{
		{ID: "a.commands.test", Section: "commands", Level: "info", Text: "Test: `{{facet \"tool\"}} test`"},
		{ID: "a.commands.verify", Section: "commands", Level: "must", Text: "Run the tests before calling a task done."},
		{ID: "a.security.x", Section: "security", Level: "never", Text: "Never log secrets."},
	}}
	m, err := model.New([]*pack.Pack{p})
	if err != nil {
		t.Fatal(err)
	}
	tgt := Targets[0]
	ws := func(dir, tool string) Workspace {
		f := map[string][]string{"tool": {tool}}
		return Workspace{Dir: dir, Rules: m.Select([]string{"a"}, f, tgt.Name), Data: model.Data{Facets: f}}
	}
	blocks, err := Blocks(tgt, m.Select([]string{"a"}, nil, tgt.Name), model.Data{}, []Workspace{ws("", "make"), ws("web", "pnpm")})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, b := range blocks[3:] { // after intro, communication, and engineering
		got = append(got, b.ID+":\n"+b.Body)
	}
	want := []string{
		"commands:\n## Commands\n\nRun each command from its workspace directory.\n\n" +
			"### In the repository root\n\n- Test: `make test`\n\n### In `web/`\n\n- Test: `pnpm test`\n\n" +
			"- Run the tests before calling a task done.\n",
		"security:\n## Security\n\n- Never log secrets.\n",
	}
	if strings.Join(got, "") != strings.Join(want, "") {
		t.Fatalf("got\n%s\nwant\n%s", strings.Join(got, ""), strings.Join(want, ""))
	}
}
