// Package e2e runs the built seniorkit binary against copies of the fixtures.
package e2e

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

const (
	fixtures = "../../../testdata/fixtures"
	golden   = "../../testdata/golden"
	schema   = "../../../schemas/cli-output.v1.json"
)

var bin string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "seniorkit-e2e")
	if err != nil {
		panic(err)
	}
	bin = filepath.Join(dir, "seniorkit")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	build := exec.Command("go", "build", "-o", bin, "../../cmd/seniorkit")
	build.Stderr = os.Stderr
	if err := build.Run(); err != nil {
		panic(err)
	}
	// The tests run inside whatever tool the developer uses: fix the host.
	// TestCodex sets it per command.
	_ = os.Setenv("SENIORKIT_AGENT", "claude")
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

type result struct {
	code           int
	stdout, stderr string
}

// run executes seniorkit in dir. Stdin is not a terminal, as in CI or an agent.
func run(t *testing.T, dir string, args ...string) result {
	t.Helper()
	cmd := exec.Command(bin, args...)
	cmd.Dir = dir
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err := cmd.Run()
	code := 0
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		code = ee.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	return result{code, out.String(), errOut.String()}
}

func copyFixture(t *testing.T, name string) string {
	t.Helper()
	dst := t.TempDir()
	copyFixtureTo(t, name, dst)
	return dst
}

func copyFixtureTo(t *testing.T, name, dst string) {
	t.Helper()
	src := filepath.Join(fixtures, name)
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, dir, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// goldenFiles lists the golden files of a fixture as slash paths.
func goldenFiles(t *testing.T, fixture string) []string {
	t.Helper()
	root := filepath.Join(golden, fixture)
	var out []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		out = append(out, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func exists(dir, name string) bool {
	_, err := os.Stat(filepath.Join(dir, name))
	return err == nil
}

func TestInitWritesGoldenFilesAndIsIdempotent(t *testing.T) {
	for _, fx := range []string{"next-app-clean", "react-vite-node-clean", "go-api-clean"} {
		t.Run(fx, func(t *testing.T) {
			dir := copyFixture(t, fx)
			r := run(t, dir, "init", "--yes")
			if r.code != 0 {
				t.Fatalf("exit %d\n%s%s", r.code, r.stdout, r.stderr)
			}
			goldens := goldenFiles(t, fx)
			if len(goldens) < 7 {
				t.Fatalf("only %d golden files for %s", len(goldens), fx)
			}
			for _, f := range goldens {
				want, err := os.ReadFile(filepath.Join(golden, fx, f))
				if err != nil {
					t.Fatal(err)
				}
				if got := read(t, dir, f); got != string(want) {
					t.Errorf("%s differs from golden", f)
				}
			}
			if !exists(dir, ".seniorkit/state.json") {
				t.Fatal("state file not written")
			}

			// SC6: a second run changes nothing.
			snapshot := func() string {
				s := read(t, dir, ".seniorkit/state.json")
				for _, f := range goldens {
					s += read(t, dir, f)
				}
				return s
			}
			before := snapshot()
			r = run(t, dir, "init", "--yes")
			if r.code != 0 || !strings.Contains(r.stdout, "No changes.") {
				t.Fatalf("second run: exit %d\n%s", r.code, r.stdout)
			}
			after := snapshot()
			if before != after {
				t.Fatal("second run modified files")
			}
		})
	}
}

// SC8: without a terminal and without --yes, nothing is ever written.
func TestNoWritesWithoutConsent(t *testing.T) {
	dir := copyFixture(t, "go-api-clean")

	r := run(t, dir, "init")
	if r.code != 3 {
		t.Fatalf("exit %d, want 3\n%s", r.code, r.stdout)
	}
	if !strings.Contains(r.stdout, "--- /dev/null") || !strings.Contains(r.stdout, "Re-run with --yes") {
		t.Fatalf("diff or hint missing:\n%s", r.stdout)
	}
	r = run(t, dir, "init", "--dry-run")
	if r.code != 0 || !strings.Contains(r.stdout, "Dry run: 22 file(s) would change.") {
		t.Fatalf("dry run: exit %d\n%s", r.code, r.stdout)
	}
	for _, f := range []string{"CLAUDE.md", "AGENTS.md", ".seniorkit", ".claude"} {
		if exists(dir, f) {
			t.Fatalf("%s written without consent", f)
		}
	}
}

// The demo scenario: custom rules survive, and only managed blocks change
// when the stack changes.
func TestCustomRulesSurviveStackChange(t *testing.T) {
	dir := copyFixture(t, "next-app-clean")
	if r := run(t, dir, "init", "--yes"); r.code != 0 {
		t.Fatal(r.stdout, r.stderr)
	}
	custom := "\n## Team rules\n\n- Deploys happen only from the release branch.\n"
	claude := filepath.Join(dir, "CLAUDE.md")
	if err := os.WriteFile(claude, []byte(read(t, dir, "CLAUDE.md")+custom), 0o644); err != nil {
		t.Fatal(err)
	}
	pkg := strings.Replace(read(t, dir, "package.json"), `"next-auth": "5.0.0",`, `"next-auth": "5.0.0",
    "@clerk/nextjs": "6.0.0",`, 1)
	if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte(pkg), 0o644); err != nil {
		t.Fatal(err)
	}

	r := run(t, dir, "init", "--yes")
	if r.code != 0 {
		t.Fatalf("exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	got := read(t, dir, "CLAUDE.md")
	if !strings.HasSuffix(got, custom) {
		t.Fatalf("custom rules lost:\n%s", got)
	}
	if !strings.Contains(got, "- Authentication: clerk, next-auth.") {
		t.Fatalf("stack block not updated:\n%s", got)
	}
	if !strings.Contains(r.stdout, "+- Authentication: clerk, next-auth.") {
		t.Fatalf("diff not shown:\n%s", r.stdout)
	}
}

func TestHandEditedBlockIsKept(t *testing.T) {
	dir := copyFixture(t, "go-api-clean")
	if r := run(t, dir, "init", "--yes"); r.code != 0 {
		t.Fatal(r.stdout, r.stderr)
	}
	edited := strings.Replace(read(t, dir, "AGENTS.md"), "- HTTP routing: chi.", "- HTTP routing: chi (v5 only).", 1)
	if err := os.WriteFile(filepath.Join(dir, "AGENTS.md"), []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	// Change the stack so the edited block would otherwise be rewritten.
	gomod := read(t, dir, "go.mod") + "\nrequire github.com/golang-jwt/jwt/v5 v5.3.0\n"
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(gomod), 0o644); err != nil {
		t.Fatal(err)
	}

	r := run(t, dir, "init", "--yes")
	if r.code != 0 {
		t.Fatalf("exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	if !strings.Contains(read(t, dir, "AGENTS.md"), "chi (v5 only)") {
		t.Fatal("hand edit overwritten")
	}
	if !strings.Contains(r.stderr, `AGENTS.md: block "stack" was edited by hand`) {
		t.Fatalf("conflict not reported:\n%s", r.stderr)
	}
	// The other file and other blocks still update (new JWT rule).
	if !strings.Contains(read(t, dir, "AGENTS.md"), "Pin the expected signing method") {
		t.Fatal("unedited security block not updated")
	}

	r = run(t, dir, "init", "--yes", "--reset-block", "AGENTS.md:stack")
	if r.code != 0 || strings.Contains(read(t, dir, "AGENTS.md"), "chi (v5 only)") {
		t.Fatalf("reset failed: exit %d\n%s", r.code, r.stderr)
	}
}

func TestSymlinkedTargetIsSkipped(t *testing.T) {
	dir := copyFixture(t, "go-api-clean")
	if err := os.WriteFile(filepath.Join(dir, "AGENTS.md"), []byte("# Shared\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("AGENTS.md", filepath.Join(dir, "CLAUDE.md")); err != nil {
		t.Skip(err)
	}
	r := run(t, dir, "init", "--yes")
	if r.code != 0 || !strings.Contains(r.stdout, "CLAUDE.md: skipped (is a symlink") {
		t.Fatalf("exit %d\n%s", r.code, r.stdout)
	}
	info, err := os.Lstat(filepath.Join(dir, "CLAUDE.md"))
	if err != nil || info.Mode()&fs.ModeSymlink == 0 {
		t.Fatal("symlink replaced")
	}
	if !strings.HasPrefix(read(t, dir, "AGENTS.md"), "# Shared\n") {
		t.Fatal("user content in AGENTS.md lost")
	}
}

func TestEmptyProject(t *testing.T) {
	dir := copyFixture(t, "empty")
	r := run(t, dir, "init", "--yes")
	if r.code != 0 || !strings.Contains(r.stdout, "No source code or manifest of a known language found") {
		t.Fatalf("exit %d\n%s", r.code, r.stdout)
	}
	if exists(dir, "CLAUDE.md") || exists(dir, ".seniorkit") {
		t.Fatal("wrote files for an unsupported project")
	}
}

func TestJSONOutputMatchesSchema(t *testing.T) {
	data, err := os.ReadFile(schema)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	c := jsonschema.NewCompiler()
	if err := c.AddResource("cli-output.v1.json", doc); err != nil {
		t.Fatal(err)
	}
	sch, err := c.Compile("cli-output.v1.json")
	if err != nil {
		t.Fatal(err)
	}

	dir := copyFixture(t, "next-app-clean")
	for _, tc := range []struct {
		args        []string
		code        int
		pending     bool
		appliedLen  int
		wantCreated bool
	}{
		{[]string{"init", "--json", "--dry-run"}, 0, true, 0, false},
		{[]string{"init", "--json"}, 3, true, 0, false},
		{[]string{"init", "--json", "--yes"}, 0, false, 30, true},
	} {
		r := run(t, dir, tc.args...)
		if r.code != tc.code {
			t.Fatalf("%v: exit %d, want %d\n%s", tc.args, r.code, tc.code, r.stderr)
		}
		inst, err := jsonschema.UnmarshalJSON(strings.NewReader(r.stdout))
		if err != nil {
			t.Fatalf("%v: stdout is not JSON: %v\n%s", tc.args, err, r.stdout)
		}
		if err := sch.Validate(inst); err != nil {
			t.Fatalf("%v: output violates schema: %v", tc.args, err)
		}
		var out struct {
			Pending bool     `json:"pending"`
			Applied []string `json:"applied"`
		}
		if err := json.Unmarshal([]byte(r.stdout), &out); err != nil {
			t.Fatal(err)
		}
		if out.Pending != tc.pending || len(out.Applied) != tc.appliedLen || exists(dir, "CLAUDE.md") != tc.wantCreated {
			t.Fatalf("%v: pending=%v applied=%v created=%v", tc.args, out.Pending, out.Applied, exists(dir, "CLAUDE.md"))
		}
	}
}

// TestMonorepo builds a repository from two clean fixtures, with no root
// manifest, and checks that each package is detected, documented, enforced
// in its own directory, and audited clean.
func TestMonorepo(t *testing.T) {
	dir := t.TempDir()
	copyFixtureTo(t, "go-api-clean", filepath.Join(dir, "api"))
	copyFixtureTo(t, "next-app-clean", filepath.Join(dir, "web"))
	if err := os.CopyFS(filepath.Join(dir, ".github"), os.DirFS(filepath.Join(dir, "api", ".github"))); err != nil {
		t.Fatal(err)
	}

	if r := run(t, dir, "init", "--yes"); r.code != 0 || !strings.Contains(r.stdout, "Workspaces:") {
		t.Fatalf("init: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	claude := read(t, dir, "CLAUDE.md")
	for _, want := range []string{"### In `api/`\n\n- Test: `go test -race ./...`", "### In `web/`\n\n- Test: `pnpm test`"} {
		if !strings.Contains(claude, want) {
			t.Errorf("CLAUDE.md lacks %q:\n%s", want, claude)
		}
	}
	if n := strings.Count(claude, "\n"); n > 150 {
		t.Errorf("CLAUDE.md has %d lines, budget 150", n)
	}
	var st struct {
		Workspaces []struct{ Dir string } `json:"workspaces"`
	}
	if err := json.Unmarshal([]byte(read(t, dir, ".seniorkit/state.json")), &st); err != nil || len(st.Workspaces) != 2 {
		t.Fatalf("state workspaces = %+v, %v", st.Workspaces, err)
	}
	if r := run(t, dir, "init", "--dry-run"); !strings.Contains(r.stdout, "No changes.") {
		t.Fatalf("second init changes files:\n%s", r.stdout)
	}

	r := run(t, dir, "audit", "--format", "json")
	var rep struct {
		Score    struct{ Overall int } `json:"score"`
		Findings []struct {
			CheckID, Severity, File string
		} `json:"findings"`
	}
	if err := json.Unmarshal([]byte(r.stdout), &rep); err != nil {
		t.Fatalf("audit: %v\n%s%s", err, r.stdout, r.stderr)
	}
	for _, f := range rep.Findings {
		if f.Severity != "low" && f.Severity != "info" {
			t.Errorf("finding above low on a clean monorepo: %+v", f)
		}
	}
	if rep.Score.Overall < 90 {
		t.Errorf("score %d, want >= 90; findings %+v", rep.Score.Overall, rep.Findings)
	}
}
