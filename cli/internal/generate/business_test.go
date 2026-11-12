package generate

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func planned(t *testing.T, dir string) map[string]string {
	t.Helper()
	plan, err := Build(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, f := range plan.Files {
		out[f.Path] = string(f.After)
	}
	return out
}

// docs/business.md is the user's file: when it exists, CLAUDE.md imports it,
// AGENTS.md points to it, and each agent uses it for its role.
func TestBusinessContext(t *testing.T) {
	dir := goProject(t)
	without := planned(t, dir)
	if strings.Contains(without["CLAUDE.md"], "Business context") {
		t.Fatal("business block without docs/business.md")
	}
	if !strings.Contains(without[".claude/agents/developer.md"], "There is no `docs/business.md` yet") {
		t.Errorf("developer lacks the ask-the-user fallback:\n%s", without[".claude/agents/developer.md"])
	}

	if err := os.MkdirAll(filepath.Join(dir, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "docs", "business.md"), []byte("# Business context\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	with := planned(t, dir)
	claude := with["CLAUDE.md"]
	if !strings.Contains(claude, "## Business context") || !strings.Contains(claude, "\n@docs/business.md\n") {
		t.Fatalf("CLAUDE.md does not import docs/business.md:\n%s", claude)
	}
	if strings.Index(claude, "id=business") > strings.Index(claude, "id=stack") {
		t.Error("business block should come before the stack")
	}
	if !strings.Contains(claude, "update `docs/business.md` in the same change") {
		t.Errorf("CLAUDE.md does not say to keep docs/business.md current:\n%s", claude)
	}
	if a := with["AGENTS.md"]; !strings.Contains(a, "Read `docs/business.md` before changing behavior.") || strings.Contains(a, "@docs/") {
		t.Errorf("AGENTS.md should name the path, not import it:\n%s", a)
	}
	want := map[string]string{
		"developer":         "update `docs/business.md` in the same change",
		"code-reviewer":     "a behavior change without the matching update to `docs/business.md`",
		"security-reviewer": "contradicts its roles and permissions",
		"test-writer":       "a test named after its `BR-n`",
		"qa-engineer":       "report a result per `BR-n`",
	}
	for name, s := range want {
		body := with[".claude/agents/"+name+".md"]
		if !strings.Contains(body, s) || strings.Contains(body, "There is no `docs/business.md`") {
			t.Errorf("%s: want %q:\n%s", name, s, body)
		}
	}
	if _, ok := with["docs/business.md"]; ok {
		t.Error("SeniorKit must never plan docs/business.md")
	}
}
