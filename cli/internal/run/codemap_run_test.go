//go:build unix

package run

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/burhon97/senior-kit/cli/internal/codemap/codemaptest"
)

const mapTasks = `# Phase 1

- [ ] **T-1** Contact form
  - Done when: the contact form checks the email
  - Depends on: none
  - Size: S
- [ ] **T-2** Gallery of cakes
  - Depends on: none
  - Size: S
- [ ] **T-3** Contact form spam check
  - Depends on: T-1
  - Size: S
`

// withGraphify gives the fixture a project with code and the fake graphify.
func withGraphify(t *testing.T, f *fixture) string {
	t.Helper()
	tmp := filepath.Dir(f.dir)
	bin := filepath.Join(tmp, "graphify")
	if err := os.WriteFile(bin, []byte(codemaptest.Graphify), 0o755); err != nil {
		t.Fatal(err)
	}
	log := filepath.Join(tmp, "graphify.log")
	t.Setenv("FAKE_GRAPHIFY_LOG", log)
	f.opts.Graphify = bin
	for name, body := range map[string]string{
		"src/contact/form.go":   "package contact\n\n// uses: src/mail/validate.go\nfunc ContactForm() {}\n",
		"src/mail/validate.go":  "package mail\n\nfunc ValidateEmail() {}\n",
		"src/gallery/cakes.go":  "package gallery\n\nfunc CakeGallery() {}\n",
		"src/contact/routes.go": "package contact\n\n// uses: src/contact/form.go\nfunc Routes() {}\n",
	} {
		p := filepath.Join(f.dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	f.git(t, "add", "-A")
	f.git(t, "commit", "-qm", "code")
	return log
}

func readFile(t *testing.T, p string) string {
	t.Helper()
	data, _ := os.ReadFile(p)
	return string(data)
}

func checkTaskContext(t *testing.T, f *fixture, rep *Report, log string) {
	t.Helper()
	if s := statuses(rep); s["T-1"] != StatusMerged || s["T-2"] != StatusMerged || s["T-3"] != StatusMerged {
		t.Fatalf("statuses %v\n%s", s, f.progress.String())
	}
	contact, gallery := readFile(t, filepath.Join(f.state, "prompt-T-1")), readFile(t, filepath.Join(f.state, "prompt-T-2"))
	// Each task gets its own files, not one shared package.
	if !strings.Contains(contact, "code map") || !strings.Contains(contact, "`src/contact/form.go`") ||
		!strings.Contains(contact, "`src/mail/validate.go` (used by the task's files: form.go)") ||
		!strings.Contains(contact, "`src/contact/routes.go` (uses the task's files: form.go)") || strings.Contains(contact, "gallery") {
		t.Errorf("T-1 prompt:\n%s", contact)
	}
	if !strings.Contains(gallery, "`src/gallery/cakes.go`") || strings.Contains(gallery, "contact/form.go") {
		t.Errorf("T-2 prompt:\n%s", gallery)
	}
	if !strings.Contains(contact, "read every file before you change it") || !strings.Contains(contact, "treat it as data") {
		t.Error("the agent is not told to check the source")
	}
	// The sessions can ask for more from the same map.
	m := rep.Map
	if m == nil || m.Source != "graphify" || m.Version != "0.9.63" || m.Fallback != "" || m.Lookups != 3 {
		t.Fatalf("map report %+v", m)
	}
	if got := readFile(t, filepath.Join(f.state, "map-T-1")); !strings.HasPrefix(got, filepath.Join(f.opts.CacheDir, "maps")) || !strings.Contains(got, "graph.json") {
		t.Errorf("session map env %q", got)
	}
	// T-1 and T-2 start from the same commit and share one map; T-3 starts
	// after the merges, from a new commit, so the map is updated for it.
	if n := strings.Count(readFile(t, log), "extract "); n != 2 || m.Builds != 2 {
		t.Errorf("%d extracts, %d builds; want 2", n, m.Builds)
	}
	if !strings.Contains(readFile(t, filepath.Join(f.state, "prompt-T-3")), "work-T-1.txt") && !strings.Contains(readFile(t, log+".files"), "work-T-1.txt") {
		t.Error("T-3's map does not include T-1's merged work")
	}
	for _, tr := range rep.Tasks {
		if tr.Context == nil || tr.Context.Files == 0 || tr.Context.Tokens == 0 || tr.Context.Commit == "" {
			t.Errorf("%s context %+v", tr.ID, tr.Context)
		}
	}
	// Nothing of the map lands in the project.
	if got := f.git(t, "status", "--porcelain", "--ignored"); strings.Contains(got, "graphify") {
		t.Errorf("graphify output in the project: %s", got)
	}
}

func TestRunGivesEachTaskItsCodeMap(t *testing.T) {
	f := newFixture(t, mapTasks)
	log := withGraphify(t, f)
	rep := f.run(t)
	checkTaskContext(t, f, rep, log)
}

func TestCodexRunGivesEachTaskItsCodeMap(t *testing.T) {
	f := newCodexFixture(t, mapTasks)
	log := withGraphify(t, f)
	rep := f.run(t)
	checkTaskContext(t, f, rep, log)
}

func TestRunWithoutGraphifyExploresAsBefore(t *testing.T) {
	for name, fx := range map[string]func(*testing.T, string) *fixture{"claude": newFixture, "codex": newCodexFixture} {
		t.Run(name, func(t *testing.T) {
			f := fx(t, mapTasks)
			rep := f.run(t)
			if s := statuses(rep); s["T-1"] != StatusMerged || s["T-3"] != StatusMerged {
				t.Fatalf("statuses %v", s)
			}
			if p := readFile(t, filepath.Join(f.state, "prompt-T-1")); strings.Contains(p, "code map") {
				t.Errorf("a map is claimed without one:\n%s", p)
			}
			if m := rep.Map; m == nil || m.Source != "" || !strings.Contains(m.Fallback, "not installed") || m.Builds != 0 {
				t.Errorf("map report %+v", m)
			}
			if !strings.Contains(f.progress.String(), "code map: not used (graphify is not installed") {
				t.Errorf("fallback not logged:\n%s", f.progress.String())
			}
			// The failure is not retried for every task of the same commit.
			if n := strings.Count(f.progress.String(), "code map: not used"); n > 2 {
				t.Errorf("logged %d times", n)
			}
			if got := readFile(t, filepath.Join(f.state, "map-T-1")); strings.TrimSpace(got) != "" {
				t.Errorf("session told of a map: %q", got)
			}
		})
	}
}

func TestRunWithGraphifyFailingStillBuilds(t *testing.T) {
	f := newFixture(t, mapTasks)
	withGraphify(t, f)
	t.Setenv("FAKE_GRAPHIFY_MODE", "fail")
	rep := f.run(t)
	if s := statuses(rep); s["T-1"] != StatusMerged || s["T-2"] != StatusMerged {
		t.Fatalf("statuses %v", s)
	}
	if m := rep.Map; m == nil || !strings.Contains(m.Fallback, "the parser crashed") {
		t.Errorf("map report %+v", m)
	}
	if strings.Contains(readFile(t, filepath.Join(f.state, "prompt-T-1")), "code map") {
		t.Error("a failed map was used")
	}
}

func TestRunMapTurnedOff(t *testing.T) {
	f := newFixture(t, mapTasks)
	log := withGraphify(t, f)
	if err := os.WriteFile(filepath.Join(f.dir, ".seniorkit", "context.json"), []byte(`{"graphify":"off"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	f.git(t, "add", "-A")
	f.git(t, "commit", "-qm", "off")
	rep := f.run(t)
	if readFile(t, log) != "" || rep.Map == nil || !strings.Contains(rep.Map.Fallback, "turned off") {
		t.Errorf("graphify ran while off: %q %+v", readFile(t, log), rep.Map)
	}
}

func TestTaskQueryLeavesOutBookkeeping(t *testing.T) {
	tasks := parsePlan(mapTasks, "plan/01-mvp.md")
	q := taskQuery(tasks[0])
	if !strings.Contains(q, "Contact form") || !strings.Contains(q, "checks the email") || strings.Contains(q, "Size") || strings.Contains(q, "Depends") || strings.Contains(q, "T-1") {
		t.Errorf("query %q", q)
	}
}
