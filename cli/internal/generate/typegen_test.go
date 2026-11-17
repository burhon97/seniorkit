package generate

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Next.js 15.5+ only has its route types after build, dev, or `next typegen`,
// so the typecheck command runs typegen first; older versions lack typegen.
func TestNextTypegenBeforeTypecheck(t *testing.T) {
	tests := []struct {
		next string
		want bool
	}{
		{"16.4.4", true}, {"^15.5.0", true}, {"~15.10.1", true}, {">=16", true}, {"latest", true}, {"canary", true},
		{"15.4.2", false}, {"^14.2.0", false}, {"13.5.6", false},
	}
	for _, tt := range tests {
		t.Run(tt.next, func(t *testing.T) {
			dir := t.TempDir()
			pkg := `{"dependencies": {"next": "` + tt.next + `", "next-auth": "16.0.0", "react": "19.0.0"},
  "devDependencies": {"typescript": "5.9.3"}}`
			if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte(pkg), 0o644); err != nil {
				t.Fatal(err)
			}
			plan, err := Build(dir, Options{})
			if err != nil {
				t.Fatal(err)
			}
			var claude string
			for _, f := range plan.Files {
				if f.Path == "CLAUDE.md" {
					claude = string(f.After)
				}
			}
			cmd := "Typecheck: `npx --no-install next typegen && npx --no-install tsc --noEmit`"
			if got := strings.Contains(claude, cmd); got != tt.want {
				t.Errorf("next %s: typegen in typecheck = %v, want %v\n%s", tt.next, got, tt.want, claude)
			}
			if !tt.want && !strings.Contains(claude, "Typecheck: `npx --no-install tsc --noEmit`") {
				t.Errorf("next %s: plain typecheck missing\n%s", tt.next, claude)
			}
		})
	}
}

// Nuxt writes .nuxt/tsconfig.json only in `nuxi prepare`, vue-tsc is the only
// compiler that reads .vue files, and the Nuxt starter has a tsconfig.json but
// no typescript package, where `npx --no-install tsc` fails every commit.
func TestNuxtTypecheckCommand(t *testing.T) {
	tests := []struct {
		name, devDeps, want string
	}{
		{"vue-tsc", `"typescript": "6.0.3", "vue-tsc": "3.1.4"`, "Typecheck: `npx --no-install nuxi prepare && npx --no-install vue-tsc -b --noEmit`"},
		{"tsc", `"typescript": "6.0.3"`, "Typecheck: `npx --no-install nuxi prepare && npx --no-install tsc -b --noEmit`"},
		{"no compiler", ``, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			pkg := `{"dependencies": {"nuxt": "^4.2.1", "vue": "^3.5.24"}, "devDependencies": {` + tt.devDeps + `}}`
			for name, body := range map[string]string{"package.json": pkg, "tsconfig.json": `{"files": []}`} {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			plan, err := Build(dir, Options{})
			if err != nil {
				t.Fatal(err)
			}
			var claude string
			for _, f := range plan.Files {
				if f.Path == "CLAUDE.md" {
					claude = string(f.After)
				}
			}
			if tt.want == "" {
				if strings.Contains(claude, "Typecheck:") {
					t.Errorf("typecheck command without a compiler installed:\n%s", claude)
				}
				return
			}
			if !strings.Contains(claude, tt.want) {
				t.Errorf("want %q in\n%s", tt.want, claude)
			}
		})
	}
}

// Vite installed only for Vitest in an API (the `nest new` starter) is not a
// frontend: no frontend agents or skills, and no single-page-app stack line.
func TestViteForTestsIsNotAFrontend(t *testing.T) {
	dir := t.TempDir()
	pkg := `{"dependencies": {"@nestjs/core": "12.0.1"}, "devDependencies": {"typescript": "6.0.3", "vite": "8.0.0", "vitest": "4.1.2"}}`
	if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte(pkg), 0o644); err != nil {
		t.Fatal(err)
	}
	plan, err := Build(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range plan.Files {
		if strings.Contains(f.Path, "frontend") {
			t.Errorf("frontend asset for a NestJS API: %s", f.Path)
		}
		if f.Path == "CLAUDE.md" && strings.Contains(string(f.After), "single-page app") {
			t.Errorf("SPA stack line for a NestJS API:\n%s", f.After)
		}
	}
}
