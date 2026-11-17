package model

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/burhon97/senior-kit/cli/internal/pack"
)

func assetPack() *pack.Pack {
	p := testPack("ts", []string{"script", "package_manager", "orm"})
	p.Verify = []pack.Verify{
		{Name: "lint", Run: `{{run "lint"}}`, When: `script == "lint"`},
		{Name: "test", Run: `{{run "test"}}`, When: `script == "test"`},
	}
	p.DepAudit = []pack.DepAudit{{Run: "pnpm audit --json", Format: "npm-audit", Files: []string{"package.json"}, When: `package_manager == "pnpm"`}}
	p.Skills = []pack.Skill{
		{ID: "ts-db", When: "orm", Body: "---\nname: ts-db\n---\nORM: {{facet \"orm\"}}\n"},
		{ID: "ts-always", Body: "always\n"},
	}
	return p
}

func TestAssetsSelectAndRender(t *testing.T) {
	a, err := NewAssets([]*pack.Pack{assetPack(), testPack("go", nil)})
	if err != nil {
		t.Fatal(err)
	}
	d := Data{Facets: map[string][]string{"script": {"test"}, "package_manager": {"pnpm"}, "orm": {"prisma"}}}

	cmds, err := a.Verify([]string{"ts"}, d)
	if err != nil || len(cmds) != 1 || cmds[0].String() != "pnpm test" || cmds[0].Pack != "ts" {
		t.Fatalf("verify = %+v, %v", cmds, err)
	}
	audits, err := a.Audits([]string{"ts"}, d)
	if err != nil || len(audits) != 1 || strings.Join(audits[0].Argv, " ") != "pnpm audit --json" {
		t.Fatalf("audits = %+v, %v", audits, err)
	}
	skills, err := a.Skills([]string{"ts"}, d)
	if err != nil || len(skills) != 2 || !strings.Contains(skills[0].Body, "ORM: prisma") {
		t.Fatalf("skills = %+v, %v", skills, err)
	}

	// Nothing from a pack that does not apply.
	if cmds, _ := a.Verify([]string{"go"}, d); len(cmds) != 0 {
		t.Fatalf("verify for go = %+v", cmds)
	}
	d.Facets["orm"] = nil
	if skills, _ := a.Skills([]string{"ts"}, d); len(skills) != 1 || skills[0].ID != "ts-always" {
		t.Fatalf("skills without orm = %+v", skills)
	}
}

func TestNewAssetsRejects(t *testing.T) {
	for name, mutate := range map[string]func(*pack.Pack){
		"unknown facet":  func(p *pack.Pack) { p.Verify[0].When = `typo == "x"` },
		"bad expression": func(p *pack.Pack) { p.DepAudit[0].When = `orm ==` },
		"bad template":   func(p *pack.Pack) { p.Skills[0].Body = "{{facet" },
	} {
		t.Run(name, func(t *testing.T) {
			p := assetPack()
			mutate(p)
			if _, err := NewAssets([]*pack.Pack{p}); err == nil {
				t.Fatal("accepted")
			}
		})
	}
}

func TestRealPacksCompile(t *testing.T) {
	packs, err := pack.LoadAll(pack.Embedded())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := NewAssets(packs); err != nil {
		t.Fatal(err)
	}
}

func TestPythonHookCommands(t *testing.T) {
	packs, err := pack.LoadAll(pack.Embedded())
	if err != nil {
		t.Fatal(err)
	}
	a, err := NewAssets(packs)
	if err != nil {
		t.Fatal(err)
	}
	all := map[string][]string{"lint": {"mypy", "ruff"}, "test": {"pytest"}}
	for pm, want := range map[string]struct{ verify, audit string }{
		"uv":     {"uv run ruff check .|uv run mypy .|uv run pytest", "uv run pip-audit --format json --progress-spinner off"},
		"poetry": {"poetry run ruff check .|poetry run mypy .|poetry run pytest", "poetry run pip-audit --format json --progress-spinner off"},
		"pip":    {"python -m ruff check .|python -m mypy .|python -m pytest", "pip-audit -r requirements.txt --format json --progress-spinner off"},
	} {
		facets := map[string][]string{"package_manager": {pm}}
		for k, v := range all {
			facets[k] = v
		}
		cmds, err := a.Verify([]string{"python"}, Data{Facets: facets})
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, c := range cmds {
			got = append(got, strings.Join(c.Argv, " "))
		}
		audits, err := a.Audits([]string{"python"}, Data{Facets: facets})
		if err != nil {
			t.Fatal(err)
		}
		if strings.Join(got, "|") != want.verify || len(audits) != 1 || strings.Join(audits[0].Argv, " ") != want.audit || audits[0].Format != "pip-audit" {
			t.Errorf("%s: verify %q, audits %+v", pm, got, audits)
		}
	}
}

// dotnet build refuses to choose between two solutions or projects at the
// root, so the C# hook runs only when exactly one kind is there.
func TestCsharpHookCommands(t *testing.T) {
	packs, err := pack.LoadAll(pack.Embedded())
	if err != nil {
		t.Fatal(err)
	}
	a, err := NewAssets(packs)
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		entry []string
		test  bool
		want  string
	}{
		{[]string{"slnx"}, true, "dotnet build --nologo|dotnet test --nologo --no-build"},
		{[]string{"sln"}, false, "dotnet build --nologo"},
		{[]string{"csproj"}, true, "dotnet build --nologo|dotnet test --nologo --no-build"},
		{[]string{"csproj", "sln"}, true, ""},
		{[]string{"sln", "slnx"}, true, ""},
		{nil, true, ""},
	} {
		facets := map[string][]string{"language": {"csharp"}}
		if tt.entry != nil {
			facets["entry"] = tt.entry
		}
		if tt.test {
			facets["test"] = []string{"xunit"}
		}
		cmds, err := a.Verify([]string{"csharp"}, Data{Facets: facets})
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, c := range cmds {
			got = append(got, strings.Join(c.Argv, " "))
		}
		if strings.Join(got, "|") != tt.want {
			t.Errorf("entry %v, test %v: verify %q, want %q", tt.entry, tt.test, got, tt.want)
		}
	}
}

func TestRustHookCommands(t *testing.T) {
	packs, err := pack.LoadAll(pack.Embedded())
	if err != nil {
		t.Fatal(err)
	}
	a, err := NewAssets(packs)
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		facets map[string][]string
		want   string
	}{
		{nil, "cargo clippy --workspace --all-targets|cargo test --workspace"},
		{map[string][]string{"test": {"nextest"}, "crate": {"bin"}}, "cargo clippy --workspace --all-targets|cargo nextest run --workspace --no-tests=pass"},
		{map[string][]string{"test": {"nextest"}, "crate": {"lib"}},
			"cargo clippy --workspace --all-targets|cargo nextest run --workspace --no-tests=pass|cargo test --workspace --doc"},
		{map[string][]string{"target": {"embedded"}}, "cargo clippy --workspace --all-targets"},
	} {
		facets := map[string][]string{"language": {"rust"}}
		for k, v := range tt.facets {
			facets[k] = v
		}
		cmds, err := a.Verify([]string{"rust"}, Data{Facets: facets})
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, c := range cmds {
			got = append(got, strings.Join(c.Argv, " "))
		}
		if strings.Join(got, "|") != tt.want {
			t.Errorf("facets %v: verify %q, want %q", tt.facets, got, tt.want)
		}
	}
}

// TestRealPackSkillsRender renders every pack's skills with all of its facet
// values, with none, and with each facet missing in turn, so a template branch
// that only runs when a facet is absent cannot fail at init time.
func TestRealPackSkillsRender(t *testing.T) {
	packs, err := pack.LoadAll(pack.Embedded())
	if err != nil {
		t.Fatal(err)
	}
	a, err := NewAssets(packs)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range packs {
		all := map[string][]string{}
		for _, r := range p.Detect.Facets {
			if !slices.Contains(all[r.Facet], r.Value) {
				all[r.Facet] = append(all[r.Facet], r.Value)
			}
		}
		sets := []map[string][]string{all, {}}
		for f := range all {
			without := maps.Clone(all)
			delete(without, f)
			sets = append(sets, without)
		}
		for _, facets := range sets {
			if _, err := a.Skills([]string{p.ID}, Data{Facets: facets}); err != nil {
				t.Errorf("%s: %v", p.ID, err)
			}
		}
	}
}
