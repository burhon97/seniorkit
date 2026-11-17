package generate

import (
	"os"
	"path/filepath"
	"testing"
)

// A facet that changes no generated file (here typechecker, once typescript
// is installed next to an existing tsconfig.json) must still be recorded, or
// the audit reports the config as stale forever and `update` says up to date.
func TestSaveStackRecordsFacetOnlyChanges(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("tsconfig.json", `{"compilerOptions": {"strict": true}}`)
	write("package.json", `{"dependencies": {"react": "19.3.1", "vite": "8.3.5"}}`)
	plan, err := Build(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := plan.Apply(func(FilePlan) bool { return true }); err != nil {
		t.Fatal(err)
	}

	write("package.json", `{"dependencies": {"react": "19.3.1", "vite": "8.3.5"}, "devDependencies": {"typescript": "6.0.3"}}`)
	plan, err = Build(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if plan.Pending() {
		t.Fatal("typechecker should not change a generated file in this project")
	}
	if !plan.StackChanged() {
		t.Fatal("StackChanged = false after a new facet")
	}
	if err := plan.SaveStack(); err != nil {
		t.Fatal(err)
	}

	plan, err = Build(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if plan.StackChanged() {
		t.Errorf("facets not recorded: previous %v, detected %v", plan.Previous.Facets, plan.Detection.Facets)
	}
}
