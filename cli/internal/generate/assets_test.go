package generate

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/burhon97/senior-kit/cli/internal/merge"
	"github.com/burhon97/senior-kit/cli/internal/render"
	"github.com/burhon97/senior-kit/cli/internal/state"
)

func wholeState(rel, content string) *state.State {
	st := &state.State{Files: map[string]state.FileInfo{}}
	if content != "" {
		st.Files[rel] = state.FileInfo{Hash: render.Hash(content)}
	}
	return st
}

func TestPlanWhole(t *testing.T) {
	const rel = ".claude/agents/a.md"
	for _, tc := range []struct {
		name     string
		onDisk   string // "" = missing
		written  string // content recorded in state; "" = never written
		want     string // "" = no longer selected
		reset    bool
		status   Status
		action   merge.Action
		keepUser bool
	}{
		{name: "create", want: "new", status: StatusCreate, action: merge.Create},
		{name: "unchanged", onDisk: "same", written: "same", want: "same", status: StatusUnchanged, action: merge.Unchanged},
		{name: "adopt identical", onDisk: "same", want: "same", status: StatusUnchanged, action: merge.Unchanged},
		{name: "update unedited", onDisk: "old", written: "old", want: "new", status: StatusUpdate, action: merge.Update},
		{name: "user edited", onDisk: "mine", written: "old", want: "new", status: StatusUnchanged, action: merge.Conflict, keepUser: true},
		{name: "user's own file", onDisk: "mine", want: "new", status: StatusUnchanged, action: merge.Conflict, keepUser: true},
		{name: "reset edited", onDisk: "mine", written: "old", want: "new", reset: true, status: StatusUpdate, action: merge.Update},
		{name: "deleted by user", written: "old", want: "new", status: StatusUnchanged, action: merge.KeptDeleted},
		{name: "reset deleted", written: "old", want: "new", reset: true, status: StatusCreate, action: merge.Create},
		{name: "unselected unedited", onDisk: "old", written: "old", status: StatusDelete, action: merge.Remove},
		{name: "unselected edited", onDisk: "mine", written: "old", status: StatusUnchanged, action: merge.Conflict, keepUser: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			if tc.onDisk != "" {
				p := filepath.Join(root, filepath.FromSlash(rel))
				if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(p, []byte(tc.onDisk), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			var want []byte
			if tc.want != "" {
				want = []byte(tc.want)
			}
			opts := Options{}
			if tc.reset {
				opts.Reset = map[string][]string{rel: {WholeFileID}}
			}
			fp, err := planWhole(root, rel, want, wholeState(rel, tc.written), opts)
			if err != nil {
				t.Fatal(err)
			}
			if fp.Status != tc.status || len(fp.Changes) != 1 || fp.Changes[0].Action != tc.action {
				t.Fatalf("status %s changes %+v, want %s/%s", fp.Status, fp.Changes, tc.status, tc.action)
			}
			if tc.keepUser && (string(fp.After) != tc.onDisk || !fp.keep) {
				t.Fatalf("user content not kept: after=%q keep=%v", fp.After, fp.keep)
			}
		})
	}
}

func gitDir(t *testing.T, config string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".git", "hooks"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".git", "config"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestPlanGitHook(t *testing.T) {
	if _, ok := planGitHook(t.TempDir(), false); ok {
		t.Fatal("reported without the flag in a non-repo")
	}
	if fp, ok := planGitHook(t.TempDir(), true); !ok || fp.Status != StatusSkipped || !strings.Contains(fp.Reason, "not the root") {
		t.Fatalf("non-repo: %+v", fp)
	}

	root := gitDir(t, "[core]\n\tbare = false\n")
	fp, ok := planGitHook(root, true)
	if !ok || fp.Status != StatusCreate || fp.mode != 0o755 || fp.track {
		t.Fatalf("install: %+v", fp)
	}
	if _, ok := planGitHook(root, false); ok {
		t.Fatal("no flag and nothing installed should not be reported")
	}
	if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(fp.Path)), []byte(render.GitHook+"# old\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if fp, ok := planGitHook(root, false); !ok || fp.Status != StatusUpdate {
		t.Fatalf("an installed hook is kept current without the flag: %+v", fp)
	}

	hooked := gitDir(t, "[core]\n\thooksPath = .husky\n[remote \"origin\"]\n\turl = x\n")
	if fp, ok := planGitHook(hooked, true); !ok || fp.Status != StatusSkipped || !strings.Contains(fp.Reason, `".husky"`) {
		t.Fatalf("hooksPath: %+v", fp)
	}
}

func TestGitConfigSection(t *testing.T) {
	root := gitDir(t, "[remote \"origin\"]\n\thooksPath = nope\n[CORE]\n  HooksPath=  /x  \n")
	if got := gitConfig(root, "core.hookspath"); got != "/x" {
		t.Fatalf("got %q", got)
	}
}

func TestFacetAndRuleDelta(t *testing.T) {
	dir := goProject(t)
	applyAll(t, dir)
	plan, err := Build(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if a, r := plan.FacetDelta(); len(a)+len(r) != 0 || len(plan.RulesAdded)+len(plan.RulesRemoved) != 0 {
		t.Fatalf("no change expected: %v %v %v %v", a, r, plan.RulesAdded, plan.RulesRemoved)
	}

	gomod := "module x\n\ngo 1.27\n\nrequire github.com/go-chi/chi/v5 v5.2.0\n"
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(gomod), 0o600); err != nil {
		t.Fatal(err)
	}
	plan, err = Build(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	added, removed := plan.FacetDelta()
	if !slices.Equal(added, []string{"router=chi"}) || len(removed) != 0 {
		t.Fatalf("facets +%v -%v", added, removed)
	}
	if !slices.Contains(plan.RulesAdded, "go.stack.router") || len(plan.RulesRemoved) != 0 {
		t.Fatalf("rules +%v -%v", plan.RulesAdded, plan.RulesRemoved)
	}
	// A router makes it a service: a backend side and a QA engineer join the team.
	var names []string
	for _, m := range plan.Team {
		names = append(names, m.Name)
	}
	if !slices.Contains(names, "backend-dev") || !slices.Contains(names, "qa-engineer") {
		t.Fatalf("team %v", names)
	}
}
