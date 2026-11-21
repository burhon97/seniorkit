package generate

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/burhon97/senior-kit/cli/internal/render"
)

func projectWith(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func plannedFile(t *testing.T, plan *Plan, path string) string {
	t.Helper()
	for _, f := range plan.Files {
		if f.Path == path {
			return string(f.After)
		}
	}
	t.Fatalf("%s not planned", path)
	return ""
}

// A language with a dedicated pack next to one without: each gets its own
// rules, the agents name both, and the generic rules never claim the
// dedicated language lacks a pack.
func TestGenericPackNextToStackPack(t *testing.T) {
	dir := projectWith(t, map[string]string{
		"go.mod":             "module example.com/api\n\ngo 1.27\n",
		"cmd/api/main.go":    "package main\n\nfunc main() {}\n",
		"infra/main.tf":      "resource \"null_resource\" \"x\" {}\n",
		"infra/variables.tf": "variable \"region\" {}\n",
	})
	plan, err := Build(dir, Options{Hosts: []string{"claude"}})
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, p := range plan.Detection.Packs {
		ids = append(ids, p.ID)
	}
	if strings.Join(ids, ",") != "go,generic" {
		t.Fatalf("packs %v, want go and generic", ids)
	}
	claude := plannedFile(t, plan, "CLAUDE.md")
	for _, want := range []string{"## Engineering standard", "go test", "terraform fmt -check", "*.tfstate", "without a dedicated SeniorKit pack"} {
		if !strings.Contains(claude, want) {
			t.Errorf("CLAUDE.md lacks %q", want)
		}
	}
	if strings.Contains(strings.ToLower(claude), "pack for the go") {
		t.Error("generic rule names Go, which has a dedicated pack")
	}
	if len(plan.Team) == 0 || plan.Team[0].Name != "developer" || plan.Team[0].Stack != "Go and Terraform" {
		t.Errorf("team %+v: want a developer for Go and Terraform", plan.Team)
	}
}

// Code in a language no pack knows yields no config, so init can say so
// instead of writing rules that would not fit.
func TestUnknownLanguageGetsNoConfig(t *testing.T) {
	dir := projectWith(t, map[string]string{"main.rkt": "#lang racket\n"})
	plan, err := Build(dir, Options{Hosts: []string{"claude"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Detection.Packs) != 0 || len(plan.Files) != 0 {
		t.Fatalf("packs %v, files %d; want none", plan.Detection.Packs, len(plan.Files))
	}
}

// A web framework the generic pack knows runs as an app gets a QA engineer in
// its team; plain code in the same language gets none.
func TestGenericQAForRunnableFrameworks(t *testing.T) {
	for _, tc := range []struct {
		name  string
		files map[string]string
		qa    bool
	}{
		{"rails", map[string]string{"Gemfile": "source \"https://rubygems.org\"\ngem \"rails\", \"~> 8.0\"\n", "config/routes.rb": "Rails.application.routes.draw do\nend\n"}, true},
		{"phoenix", map[string]string{"mix.exs": "defmodule App.MixProject do\n  defp deps, do: [{:phoenix, \"~> 1.8\"}]\nend\n", "lib/app.ex": "defmodule App do\nend\n"}, true},
		{"plain ruby", map[string]string{"Gemfile": "source \"https://rubygems.org\"\ngem \"rspec\"\n", "lib/a.rb": "puts 1\n"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			plan, err := Build(projectWith(t, tc.files), Options{Hosts: []string{"claude"}})
			if err != nil {
				t.Fatal(err)
			}
			hasQA := slices.ContainsFunc(plan.Team, func(m render.Member) bool { return m.Name == "qa-engineer" })
			if hasQA != tc.qa {
				t.Fatalf("qa-engineer in team: %v, want %v", hasQA, tc.qa)
			}
		})
	}
}
