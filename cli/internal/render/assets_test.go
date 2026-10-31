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
	files, err := Agents("Go", m.Select([]string{"go"}, nil, model.TargetClaude), model.Data{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 3 {
		t.Fatalf("got %d agents, want 3", len(files))
	}
	want := map[string][]string{
		".claude/agents/code-reviewer.md":     {"name: code-reviewer", "this Go project", "- Pass ctx first.", "   - Test: `go test ./...`"},
		".claude/agents/security-reviewer.md": {"name: security-reviewer", "- Never build SQL strings."},
		".claude/agents/test-writer.md":       {"name: test-writer", "- Run tests with -race.", "- Test: `go test ./...`"},
	}
	for _, f := range files {
		for _, s := range want[f.Path] {
			if !strings.Contains(string(f.Content), s) {
				t.Errorf("%s: missing %q\n%s", f.Path, s, f.Content)
			}
		}
		if strings.Contains(string(f.Content), "<no value>") {
			t.Errorf("%s: unrendered template value", f.Path)
		}
	}
	// The security reviewer does not get testing rules.
	if strings.Contains(string(files[1].Content), "-race") {
		t.Error("security-reviewer carries testing rules")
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
	files, err := Agents("Go", rules, model.Data{}, ws)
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
