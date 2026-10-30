package model

import (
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
