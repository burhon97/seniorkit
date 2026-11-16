//go:build unix

package codemap

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/burhon97/senior-kit/cli/internal/codemap/codemaptest"
)

type repoFixture struct {
	dir, bin, log, cache string
}

func newRepo(t *testing.T) *repoFixture {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	for _, k := range []string{"GIT_AUTHOR_NAME", "GIT_COMMITTER_NAME"} {
		t.Setenv(k, "T")
	}
	for _, k := range []string{"GIT_AUTHOR_EMAIL", "GIT_COMMITTER_EMAIL"} {
		t.Setenv(k, "t@example.com")
	}
	tmp := t.TempDir()
	r := &repoFixture{dir: filepath.Join(tmp, "app"), bin: filepath.Join(tmp, "graphify"), log: filepath.Join(tmp, "graphify.log"), cache: filepath.Join(tmp, "cache")}
	if err := os.WriteFile(r.bin, []byte(codemaptest.Graphify), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FAKE_GRAPHIFY_LOG", r.log)
	r.write(t, map[string]string{
		".gitignore":          ".env.local\n",
		"src/auth/login.go":   "package auth\n\n// uses: src/auth/session.go\nfunc Login() {}\n",
		"src/auth/session.go": "package auth\n\nfunc CreateSession() {}\n",
		"src/shop/cart.go":    "package shop\n\nfunc AddItem() {}\n",
		"deploy/key.pem":      "-----BEGIN KEY-----\n",
		"config/.env.prod":    "SECRET=committed-by-mistake\n",
		".env.local":          "SECRET=local\n",
	})
	r.git(t, "init", "-q", "-b", "main")
	r.git(t, "add", "-A")
	r.git(t, "add", "-f", "config/.env.prod")
	r.git(t, "commit", "-qm", "start")
	return r
}

func (r *repoFixture) write(t *testing.T, files map[string]string) {
	t.Helper()
	for name, body := range files {
		p := filepath.Join(r.dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func (r *repoFixture) git(t *testing.T, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", r.dir}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func (r *repoFixture) build(t *testing.T) (*Map, error) {
	t.Helper()
	return Builder{Bin: r.bin, CacheDir: r.cache}.Build(context.Background(), r.dir, filepath.Join(r.dir, ".git"), r.git(t, "rev-parse", "HEAD"))
}

func (r *repoFixture) extracts(t *testing.T) int {
	t.Helper()
	data, _ := os.ReadFile(r.log)
	return strings.Count(string(data), "extract ")
}

func read(t *testing.T, p string) string {
	t.Helper()
	data, _ := os.ReadFile(p)
	return string(data)
}

func TestBuildMapsTheCommitNotTheCheckout(t *testing.T) {
	r := newRepo(t)
	t.Setenv("ANTHROPIC_API_KEY", "sk-test")
	t.Setenv("OPENAI_API_KEY", "sk-test")
	// An uncommitted change is the user's: it is not mapped and not touched.
	r.write(t, map[string]string{"src/shop/cart.go": "package shop\n\nfunc Uncommitted() {}\n"})
	m, err := r.build(t)
	if err != nil {
		t.Fatal(err)
	}
	if m.Reused || m.Version != "0.9.63" || m.Commit != r.git(t, "rev-parse", "HEAD") || m.Files != 3 || m.Tokens <= 0 {
		t.Errorf("map %+v", m)
	}
	args := read(t, r.log)
	if !strings.Contains(args, "--code-only") || !strings.Contains(args, "--no-cluster") || !strings.Contains(args, "--out "+Builder{CacheDir: r.cache}.Dir(filepath.Join(r.dir, ".git"))) {
		t.Errorf("graphify args: %s", args)
	}
	if env := read(t, r.log+".env"); env != "" {
		t.Errorf("graphify saw AI keys: %s", env)
	}
	files := read(t, r.log+".files")
	for _, f := range []string{".env", "key.pem", ".env.local"} {
		if strings.Contains(files, f) {
			t.Errorf("%s was given to graphify:\n%s", f, files)
		}
	}
	if !strings.Contains(files, "src/auth/login.go") {
		t.Errorf("snapshot:\n%s", files)
	}
	pkg := m.Select(Query{Text: "login"})
	if got := paths(pkg, RoleUses); len(got) != 1 || got[0] != "src/auth/session.go" {
		t.Errorf("package %+v", pkg)
	}
	if pkg := m.Select(Query{Text: "uncommitted"}); len(pkg.Files) != 0 {
		t.Error("the uncommitted change was mapped")
	}
	// Nothing was written to the project; the user's change is intact.
	if got := r.git(t, "status", "--porcelain"); got != "M src/shop/cart.go" {
		t.Errorf("checkout changed: %q", got)
	}
	if strings.Contains(read(t, filepath.Join(r.dir, "src/shop/cart.go")), "AddItem") {
		t.Error("the user's change was overwritten")
	}
}

func TestBuildReusesAndRefreshes(t *testing.T) {
	r := newRepo(t)
	if _, err := r.build(t); err != nil {
		t.Fatal(err)
	}
	m, err := r.build(t)
	if err != nil || !m.Reused || r.extracts(t) != 1 {
		t.Fatalf("same commit not reused: %+v %v, %d extracts", m, err, r.extracts(t))
	}
	// A worktree shares the repository's map, as long as it is the same commit.
	wt := filepath.Join(t.TempDir(), "wt")
	r.git(t, "worktree", "add", "-q", "-b", "task", wt)
	a, err := Ask(context.Background(), Lookup{Dir: wt, Text: "login", CacheDir: r.cache, Bin: r.bin, Env: func(string) string { return "" }})
	if err != nil || !a.Map.Reused || len(a.Files) == 0 || r.extracts(t) != 1 {
		t.Fatalf("worktree lookup: %+v %v, %d extracts", a, err, r.extracts(t))
	}
	// A new commit is mapped again; a deleted file leaves the snapshot.
	r.git(t, "rm", "-q", "src/shop/cart.go")
	r.write(t, map[string]string{"src/shop/checkout.go": "package shop\n\nfunc Checkout() {}\n"})
	r.git(t, "add", "-A")
	r.git(t, "commit", "-qm", "checkout")
	m, err = r.build(t)
	if err != nil || m.Reused || r.extracts(t) != 2 {
		t.Fatalf("new commit not rebuilt: %+v %v", m, err)
	}
	if files := read(t, r.log+".files"); strings.Contains(files, "cart.go") || !strings.Contains(files, "checkout.go") {
		t.Errorf("snapshot not updated:\n%s", files)
	}
	if pkg := m.Select(Query{Text: "checkout"}); len(pkg.Files) != 1 {
		t.Errorf("new code not found: %+v", pkg)
	}
	// A new Graphify version is mapped again too.
	t.Setenv("FAKE_GRAPHIFY_VERSION", "1.0.0")
	if m, err := r.build(t); err != nil || m.Reused || r.extracts(t) != 3 {
		t.Errorf("new version not rebuilt: %+v %v", m, err)
	}
}

func TestBuildFailures(t *testing.T) {
	r := newRepo(t)
	if _, err := (Builder{Bin: filepath.Join(t.TempDir(), "none"), CacheDir: r.cache}).Build(context.Background(), r.dir, filepath.Join(r.dir, ".git"), "HEAD"); !errors.Is(err, ErrNotInstalled) {
		t.Errorf("missing graphify: %v", err)
	}
	t.Setenv("FAKE_GRAPHIFY_MODE", "fail")
	if _, err := r.build(t); err == nil || !strings.Contains(err.Error(), "the parser crashed") {
		t.Errorf("failing graphify: %v", err)
	}
	t.Setenv("FAKE_GRAPHIFY_MODE", "bad")
	if _, err := r.build(t); err == nil || !strings.Contains(err.Error(), "no usable map") {
		t.Errorf("broken output: %v", err)
	}
	// A failed build never leaves a map that looks current.
	t.Setenv("FAKE_GRAPHIFY_MODE", "")
	if m, err := r.build(t); err != nil || m.Reused {
		t.Errorf("after failures: %+v %v", m, err)
	}
}

func TestAskInATaskSessionNeverBuilds(t *testing.T) {
	r := newRepo(t)
	m, err := r.build(t)
	if err != nil {
		t.Fatal(err)
	}
	env := map[string]string{"SENIORKIT_MAP": m.Path, "SENIORKIT_MAP_COMMIT": "0123456789"}
	// No graphify on PATH and none given: it must read the run's map.
	a, err := Ask(context.Background(), Lookup{Dir: r.dir, Text: "session", CacheDir: t.TempDir(), Bin: "/nonexistent", Env: func(k string) string { return env[k] }})
	if err != nil {
		t.Fatal(err)
	}
	if a.Map.Commit != m.Commit || len(a.Files) == 0 || len(a.Notes) != 1 || !strings.Contains(a.Notes[0], "newer") || r.extracts(t) != 1 {
		t.Errorf("answer %+v", a)
	}
	// Turned off, it says so instead of answering.
	r.write(t, map[string]string{ConfigPath: `{"graphify":"off"}`})
	if _, err := Ask(context.Background(), Lookup{Dir: r.dir, Text: "session", Env: func(k string) string { return env[k] }}); err == nil || !strings.Contains(err.Error(), "off") {
		t.Errorf("off: %v", err)
	}
	// Outside a run, uncommitted changes are named as missing from the map.
	r.write(t, map[string]string{ConfigPath: `{}`})
	r.git(t, "add", ConfigPath)
	r.git(t, "commit", "-qm", "config")
	r.write(t, map[string]string{"src/auth/login.go": "package auth\n"})
	a, err = Ask(context.Background(), Lookup{Dir: r.dir, Text: "login", CacheDir: r.cache, Bin: r.bin, Env: func(string) string { return "" }})
	if err != nil || len(a.Notes) != 1 || !strings.Contains(a.Notes[0], "uncommitted") {
		t.Errorf("dirty checkout: %+v %v", a, err)
	}
}
