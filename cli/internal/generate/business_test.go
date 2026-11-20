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
	// A server, so there is a running app and a QA engineer to brief.
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n\nimport \"net/http\"\n\nfunc main() { _ = http.NewServeMux() }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	without := planned(t, dir)
	if strings.Contains(without["CLAUDE.md"], "Business context") {
		t.Fatal("business block without docs/business.md")
	}
	if !strings.Contains(without[".claude/agents/backend-dev.md"], "There is no `docs/business.md` yet") {
		t.Errorf("backend-dev lacks the ask-the-user fallback:\n%s", without[".claude/agents/backend-dev.md"])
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
		"backend-dev":       "update `docs/business.md` in the same change",
		"backend-reviewer":  "a behavior change without the matching update to `docs/business.md`",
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

// plan/README.md is the user's file: when it exists, CLAUDE.md and AGENTS.md
// point to it (without importing it), after the business block.
func TestPlanBlock(t *testing.T) {
	dir := goProject(t)
	if strings.Contains(planned(t, dir)["CLAUDE.md"], "## Plan") {
		t.Fatal("plan block without plan/README.md")
	}
	for _, f := range []string{"docs/business.md", "plan/README.md"} {
		if err := os.MkdirAll(filepath.Join(dir, filepath.Dir(f)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, f), []byte("# x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got := planned(t, dir)
	for _, name := range []string{"CLAUDE.md", "AGENTS.md"} {
		md := got[name]
		if !strings.Contains(md, "## Plan") || !strings.Contains(md, "mark it done there in the same change") || strings.Contains(md, "@plan/") {
			t.Errorf("%s: missing plan block, or it imports the plan:\n%s", name, md)
		}
		if b, p, s := strings.Index(md, "id=business"), strings.Index(md, "id=plan"), strings.Index(md, "id=stack"); b >= p || p >= s {
			t.Errorf("%s: want business, plan, stack in order", name)
		}
	}
	if _, ok := got["plan/README.md"]; ok {
		t.Error("SeniorKit must never plan plan/README.md")
	}
}

// docs/deploy.md is the user's file: when it exists, CLAUDE.md and AGENTS.md
// point to it (without importing it), after the plan block.
func TestDeployBlock(t *testing.T) {
	dir := goProject(t)
	if strings.Contains(planned(t, dir)["CLAUDE.md"], "## Deploy") {
		t.Fatal("deploy block without docs/deploy.md")
	}
	for _, f := range []string{"plan/README.md", "docs/deploy.md"} {
		if err := os.MkdirAll(filepath.Join(dir, filepath.Dir(f)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, f), []byte("# x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got := planned(t, dir)
	for _, name := range []string{"CLAUDE.md", "AGENTS.md"} {
		md := got[name]
		if !strings.Contains(md, "## Deploy") || !strings.Contains(md, "without the user's clear yes") || strings.Contains(md, "@docs/deploy") {
			t.Errorf("%s: missing deploy block, or it imports the file:\n%s", name, md)
		}
		if p, d, s := strings.Index(md, "id=plan"), strings.Index(md, "id=deploy"), strings.Index(md, "id=stack"); p >= d || d >= s {
			t.Errorf("%s: want plan, deploy, stack in order", name)
		}
	}
	if _, ok := got["docs/deploy.md"]; ok {
		t.Error("SeniorKit must never plan docs/deploy.md")
	}
}
