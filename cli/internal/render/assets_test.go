package render

import (
	"strings"
	"testing"

	"github.com/burhon97/senior-kit/cli/internal/model"
	"github.com/burhon97/senior-kit/cli/internal/pack"
)

func TestAgentsCarryTheSelectedRules(t *testing.T) {
	p := &pack.Pack{ID: "go", Rules: []pack.Rule{
		{ID: "go.security.sql", Section: "security", Level: "never", Text: "Never build SQL strings."},
		{ID: "go.testing.race", Section: "testing", Level: "must", Text: "Run tests with -race."},
		{ID: "go.commands.test", Section: "commands", Level: "info", Text: "Test: `go test ./...`"},
		{ID: "go.architecture.ctx", Section: "architecture", Level: "must", Text: "Pass ctx first."},
	}}
	m, err := model.New([]*pack.Pack{p})
	if err != nil {
		t.Fatal(err)
	}
	rules := m.Select([]string{"go"}, nil, model.TargetClaude)
	side := Side{Stack: "Go", Rules: rules}
	backend := side
	backend.Role = pack.RoleBackend
	files, err := Agents(AgentSet{Whole: side, Sides: []Side{backend}})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]string{
		".claude/agents/backend-dev.md":       {"name: backend-dev", "senior/staff backend engineer", "- Pass ctx first.", "- Test: `go test ./...`", "backend-reviewer"},
		".claude/agents/backend-reviewer.md":  {"name: backend-reviewer", "senior/staff backend engineer", "- Pass ctx first.", "- Never build SQL strings.", "backend-dev"},
		".claude/agents/security-reviewer.md": {"name: security-reviewer", "- Never build SQL strings."},
		".claude/agents/test-writer.md":       {"name: test-writer", "- Run tests with -race.", "- Test: `go test ./...`"},
		".claude/agents/qa-engineer.md":       {"name: qa-engineer", "senior/staff QA engineer", "- Run tests with -race.", "- Test: `go test ./...`", "never edit project files"},
	}
	if len(files) != len(want) {
		t.Fatalf("got %d agents, want %d", len(files), len(want))
	}
	for _, f := range files {
		body := string(f.Content)
		for _, s := range want[f.Path] {
			if !strings.Contains(body, s) {
				t.Errorf("%s: missing %q\n%s", f.Path, s, body)
			}
		}
		if strings.Contains(body, "<no value>") {
			t.Errorf("%s: unrendered template value", f.Path)
		}
	}
	// The security reviewer does not get testing rules.
	if strings.Contains(string(files[2].Content), "-race") {
		t.Error("security-reviewer carries testing rules")
	}
}

func TestAgentsPerSideWithRoleSkills(t *testing.T) {
	skill := func(id, role string, agents ...string) model.Skill {
		return model.Skill{ID: id, Role: role, Agents: agents,
			Body: "---\nname: " + id + "\ndescription: \"About " + id + ".\"\n---\n"}
	}
	skills := []model.Skill{
		skill("typescript-frontend-architecture", pack.RoleFrontend, pack.AgentDev, pack.AgentReviewer),
		skill("typescript-frontend-security", pack.RoleFrontend, pack.AgentDev, pack.AgentReviewer, pack.AgentSecurity),
		skill("go-testing", pack.RoleBackend, pack.AgentDev, pack.AgentReviewer, pack.AgentTest),
		skill("typescript-frontend-qa", pack.RoleFrontend, pack.AgentQA),
		skill("go-api-qa", pack.RoleBackend, pack.AgentQA),
	}
	set := AgentSet{
		Whole: Side{Stack: "TypeScript and Go"},
		Sides: []Side{
			{Role: pack.RoleFrontend, Stack: "TypeScript", Dirs: []string{"web"}},
			{Role: pack.RoleBackend, Stack: "Go", Dirs: []string{"api"}},
		},
		Skills: skills,
	}
	files, err := Agents(set)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	var order []string
	for _, f := range files {
		got[f.Path] = string(f.Content)
		order = append(order, f.Path)
	}
	wantOrder := []string{
		".claude/agents/frontend-dev.md", ".claude/agents/frontend-reviewer.md",
		".claude/agents/backend-dev.md", ".claude/agents/backend-reviewer.md",
		".claude/agents/security-reviewer.md", ".claude/agents/test-writer.md", ".claude/agents/qa-engineer.md",
	}
	if strings.Join(order, ",") != strings.Join(wantOrder, ",") {
		t.Fatalf("agents %v, want %v", order, wantOrder)
	}
	has := func(path string, subs ...string) {
		t.Helper()
		for _, s := range subs {
			if !strings.Contains(got[path], s) {
				t.Errorf("%s lacks %q:\n%s", path, s, got[path])
			}
		}
	}
	lacks := func(path string, subs ...string) {
		t.Helper()
		for _, s := range subs {
			if strings.Contains(got[path], s) {
				t.Errorf("%s has %q:\n%s", path, s, got[path])
			}
		}
	}
	has(wantOrder[0], "Senior/Staff frontend engineer for this TypeScript project", "tools: Read, Write, Edit, Glob, Grep, Bash, Skill\nskills:\n  - typescript-frontend-architecture\n  - typescript-frontend-security\n---",
		"lives in `web/`", "- `typescript-frontend-architecture`: About typescript-frontend-architecture.", "frontend-reviewer")
	lacks(wantOrder[0], "go-testing")
	has(wantOrder[3], "  - go-testing", "lives in `api/`", "after backend-dev")
	lacks(wantOrder[3], "typescript-frontend")
	has(wantOrder[4], "  - typescript-frontend-security\n---")
	lacks(wantOrder[4], "go-testing", "typescript-frontend-architecture")
	has(wantOrder[5], "  - go-testing\n---")
	// QA covers both sides and gets only QA skills; dev agents never get them.
	has(wantOrder[6], "skills:\n  - typescript-frontend-qa\n  - go-api-qa\n---")
	lacks(wantOrder[6], "tools:", "go-testing")
	lacks(wantOrder[0], "typescript-frontend-qa")
}

func TestAgentsWithoutSides(t *testing.T) {
	skills := []model.Skill{{ID: "go-testing", Role: pack.RoleBackend, Agents: []string{pack.AgentDev, pack.AgentTest}, Body: "---\nname: go-testing\ndescription: x\n---\n"}}
	files, err := Agents(AgentSet{Whole: Side{Stack: "Go"}, Skills: skills})
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range files {
		names = append(names, f.Path)
	}
	want := ".claude/agents/developer.md,.claude/agents/code-reviewer.md,.claude/agents/security-reviewer.md,.claude/agents/test-writer.md,.claude/agents/qa-engineer.md"
	if strings.Join(names, ",") != want {
		t.Fatalf("got %v", names)
	}
	if !strings.Contains(string(files[0].Content), "  - go-testing") {
		t.Errorf("developer does not preload skills of any role:\n%s", files[0].Content)
	}
	if !strings.Contains(string(files[1].Content), "Check `.claude/skills/`") {
		t.Errorf("no-skill fallback missing:\n%s", files[1].Content)
	}
}

func TestSkillsPaths(t *testing.T) {
	got := Skills([]model.Skill{{ID: "go-http-endpoint", Body: "x"}})
	if len(got) != 1 || got[0].Path != ".claude/skills/go-http-endpoint/SKILL.md" || string(got[0].Content) != "x" {
		t.Fatalf("got %+v", got)
	}
}

func TestGitHookDegradesWithoutBinary(t *testing.T) {
	for _, s := range []string{"#!/bin/sh\n", GitHookMarker, "command -v seniorkit", "exit 0", "exec seniorkit hook git-pre-commit"} {
		if !strings.Contains(GitHook, s) {
			t.Errorf("git hook missing %q", s)
		}
	}
}

func TestAgentsListCommandsPerWorkspace(t *testing.T) {
	p := &pack.Pack{ID: "go", Version: "1.0.0", Rules: []pack.Rule{
		{ID: "go.commands.test", Section: "commands", Level: "info", Text: "Test: `go test ./...`"},
		{ID: "go.commands.verify", Section: "commands", Level: "must", Text: "Run the tests before calling a task done."},
	}}
	m, err := model.New([]*pack.Pack{p})
	if err != nil {
		t.Fatal(err)
	}
	rules := m.Select([]string{"go"}, nil, model.TargetClaude)
	ws := []Workspace{{Dir: "api", Rules: rules}, {Dir: "cli", Rules: rules}}
	files, err := Agents(AgentSet{Whole: Side{Stack: "Go", Rules: rules, Workspaces: ws}})
	if err != nil {
		t.Fatal(err)
	}
	body := string(files[0].Content)
	for _, want := range []string{"In `api/`: Test: `go test ./...`", "In `cli/`: Test: `go test ./...`"} {
		if !strings.Contains(body, want) {
			t.Errorf("%s lacks %q:\n%s", files[0].Path, want, body)
		}
	}
	if n := strings.Count(body, "Run the tests before calling a task done."); n != 1 {
		t.Errorf("guidance appears %d times, want once:\n%s", n, body)
	}
}
