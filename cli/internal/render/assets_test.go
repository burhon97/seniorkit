package render

import (
	"strings"
	"testing"

	"github.com/burhon97/senior-kit/cli/internal/model"
	"github.com/burhon97/senior-kit/cli/internal/pack"
)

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
			{Role: pack.RoleFrontend, Stack: "TypeScript (React)", Dirs: []string{"web"}},
			{Role: pack.RoleBackend, Stack: "Go (chi)", Dirs: []string{"api"}},
		},
		Skills: skills,
	}
	files, err := Agents(set, Claude)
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
	for _, p := range wantOrder {
		// Skills load on demand and rules come from CLAUDE.md: nothing preloaded or repeated.
		lacks(p, "\nskills:", "## Rules\n\n- Keep", "## Commands")
		has(p, "Senior/Staff", "CLAUDE.md is already in your context", "Keep it short and plain")
	}
	has(wantOrder[0], "senior/staff frontend engineer", "production TypeScript (React) systems", "lives in `web/`",
		"(only the ones you need): `typescript-frontend-architecture`, `typescript-frontend-security`, and any skill", "frontend-reviewer")
	lacks(wantOrder[0], "go-testing", "typescript-frontend-qa")
	has(wantOrder[3], "`go-testing`", "lives in `api/`", "after backend-dev")
	lacks(wantOrder[3], "typescript-frontend")
	has(wantOrder[4], "`typescript-frontend-security`, and any skill")
	lacks(wantOrder[4], "go-testing", "typescript-frontend-architecture")
	has(wantOrder[5], "`go-testing`, and any skill")
	has(wantOrder[6], "`typescript-frontend-qa`, `go-api-qa`, and any skill", "never edit project files")
	lacks(wantOrder[6], "tools:")
}

func TestAgentsWithoutSides(t *testing.T) {
	skills := []model.Skill{{ID: "go-testing", Role: pack.RoleBackend, Agents: []string{pack.AgentDev, pack.AgentTest}, Body: "---\nname: go-testing\ndescription: x\n---\n"}}
	files, err := Agents(AgentSet{Whole: Side{Stack: "Go"}, Skills: skills}, Claude)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range files {
		names = append(names, f.Path)
	}
	want := ".claude/agents/developer.md,.claude/agents/code-reviewer.md,.claude/agents/security-reviewer.md,.claude/agents/test-writer.md"
	if strings.Join(names, ",") != want {
		t.Fatalf("got %v (no pack QA skill, so no app to run and no QA engineer)", names)
	}
	if !strings.Contains(string(files[0].Content), "`go-testing`") {
		t.Errorf("developer does not list skills of any role:\n%s", files[0].Content)
	}
	if !strings.Contains(string(files[1].Content), "project skill in `.claude/skills/`") {
		t.Errorf("no-skill fallback missing:\n%s", files[1].Content)
	}
}

func TestSkillsPaths(t *testing.T) {
	got := Skills([]model.Skill{{ID: "go-http-endpoint", Body: "x"}}, Claude)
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

// The QA engineer tests the running app, so it exists only when a detected
// pack says how to run it; the core skills alone do not count.
func TestQAEngineerOnlyForRunnableApps(t *testing.T) {
	has := func(skills []model.Skill) bool {
		files, err := Agents(AgentSet{Whole: Side{Stack: "Go"}, Skills: skills}, Claude)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			if f.Path == ".claude/agents/qa-engineer.md" {
				return true
			}
		}
		return false
	}
	if has(CoreSkills()) {
		t.Error("QA engineer generated with only the core skills")
	}
	qa := model.Skill{Pack: "go", ID: "go-api-qa", Agents: []string{pack.AgentQA}, Body: "---\nname: go-api-qa\ndescription: x\n---\n"}
	if !has(append(CoreSkills(), qa)) {
		t.Error("no QA engineer although a pack ships a QA skill")
	}
}
