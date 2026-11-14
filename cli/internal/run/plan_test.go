package run

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// The format /seniorkit:plan writes, plus the bold-field variant models
// sometimes use.
const planMD = `# Phase 1: MVP

- [x] **T-1** Set up the database and test tools
  - Why: everything stores data.
  - Done when: the site connects to PostgreSQL; ` + "`npm test`" + ` runs.
  - Depends on: none
  - Size: M
- [ ] **T-2** Sign-in for owner and stylists
  - Why: protects salon data.
  - Done when: staff pages need sign-in (BR-8).
  - **Depends on:** T-1
  - **Size:** M
  - Area: auth
- [ ] **T-3** Free-times finder
  - Depends on: T-1
  - Size: S
  - Area: Booking
- [ ] **T-4** Client booking page
  - Depends on: T-3, T-2
  - Size: L

## Later

- Phase 2: one line, not a task.
`

func TestParsePlan(t *testing.T) {
	tasks := parsePlan(planMD, "plan/01-mvp.md")
	if len(tasks) != 4 {
		t.Fatalf("got %d tasks: %+v", len(tasks), tasks)
	}
	want := []struct {
		id, size, area string
		done, excl     bool
		deps           []string
	}{
		{"T-1", "M", "", true, true, nil},
		{"T-2", "M", "auth", false, false, []string{"T-1"}},
		{"T-3", "S", "booking", false, false, []string{"T-1"}},
		{"T-4", "L", "", false, false, []string{"T-3", "T-2"}},
	}
	for i, w := range want {
		g := tasks[i]
		if g.ID != w.id || g.Size != w.size || g.Area != w.area || g.Done != w.done || g.Exclusive != w.excl || !slices.Equal(g.Depends, w.deps) {
			t.Errorf("task %d = %+v, want %+v", i, g, w)
		}
	}
	if tasks[1].Title != "Sign-in for owner and stylists" || tasks[1].File != "plan/01-mvp.md" {
		t.Errorf("title or file: %+v", tasks[1])
	}
}

func TestReady(t *testing.T) {
	ready := Ready(parsePlan(planMD, "p.md"))
	var ids []string
	for _, r := range ready {
		ids = append(ids, r.ID)
	}
	if !slices.Equal(ids, []string{"T-2", "T-3"}) {
		t.Fatalf("ready %v, want T-2 T-3 (T-4 waits for both)", ids)
	}
	if got := Ready([]Task{{ID: "T-9", Depends: []string{"T-404"}}}); len(got) != 0 {
		t.Errorf("an unknown dependency must block: %v", got)
	}
}

func TestLoadPlanSkipsReadme(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, PlanDir), 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, PlanDir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("README.md", "- [ ] **T-99** not a task file\n")
	if _, err := LoadPlan(dir); err == nil {
		t.Fatal("a plan without phase files must be an error")
	}
	write("01-mvp.md", planMD)
	write("02-next.md", "- [ ] **T-5** Reminders\n  - Depends on: T-4\n")
	tasks, err := LoadPlan(dir)
	if err != nil || len(tasks) != 5 || tasks[4].ID != "T-5" || tasks[4].File != "plan/02-next.md" {
		t.Fatalf("got %+v, %v", tasks, err)
	}
}

func TestConflicts(t *testing.T) {
	a, b := Task{ID: "T-1", Area: "auth"}, Task{ID: "T-2", Area: "auth"}
	if !conflicts(a, b) {
		t.Error("same area must conflict")
	}
	if conflicts(a, Task{ID: "T-3", Area: "booking"}) || conflicts(Task{ID: "T-4"}, Task{ID: "T-5"}) {
		t.Error("different or no areas must not conflict")
	}
	if !conflicts(Task{ID: "T-6", Exclusive: true}, Task{ID: "T-7"}) {
		t.Error("an exclusive task must run alone")
	}
}
