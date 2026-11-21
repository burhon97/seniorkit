package checks

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/burhon97/senior-kit/cli/internal/audit"
	"github.com/burhon97/senior-kit/cli/internal/detect"
	"github.com/burhon97/senior-kit/cli/internal/scan"
	"github.com/burhon97/senior-kit/cli/internal/state"
)

func input(t *testing.T, packs []string, files map[string]string) *audit.Input {
	t.Helper()
	root := t.TempDir()
	for p, c := range files {
		full := filepath.Join(root, p)
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(c), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	idx, err := scan.Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	return &audit.Input{Root: root, Index: idx, Packs: packs, Facets: detect.Facets{}}
}

func run(t *testing.T, id string, in *audit.Input) []audit.Finding {
	t.Helper()
	for _, c := range Builtin() {
		if c.ID != id {
			continue
		}
		if c.Applies != nil && !c.Applies(in) {
			return nil
		}
		fs, err := c.Run(context.Background(), in)
		if err != nil {
			t.Fatal(err)
		}
		return fs
	}
	t.Fatalf("no check %s", id)
	return nil
}

func lines(fs []audit.Finding) []int {
	var out []int
	for _, f := range fs {
		out = append(out, f.Line)
	}
	return out
}

// goSrc wraps a function body in a file with the usual imports.
func goSrc(body string) string {
	return `package p

import (
	"crypto/tls"
	"database/sql"
	"fmt"
	"math/rand"
	"net/http"
	"os/exec"
	"context"
)

var _ = []any{tls.Config{}, sql.DB{}, fmt.Sprint, rand.Int, http.StatusOK, exec.Command, context.Background}

` + body
}

func TestGoChecks(t *testing.T) {
	for _, tc := range []struct {
		check string
		body  string
		want  int // findings
	}{
		{"go.sql-string-build", `func f(db *sql.DB, id string) { db.Query("SELECT * FROM t WHERE id = " + id) }`, 1},
		{"go.sql-string-build", `func f(db *sql.DB, id string) { q := fmt.Sprintf("DELETE FROM t WHERE id = %s", id); db.ExecContext(context.Background(), q) }`, 1},
		{"go.sql-string-build", `func f(db *sql.DB, id string) { q := "SELECT 1"; q += " WHERE x = " + id; db.Query(q) }`, 1},
		{"go.sql-string-build", `func f(db *sql.DB, id string) { db.Query("SELECT * FROM t WHERE id = $1", id) }`, 0},
		{"go.sql-string-build", `func f(db *sql.DB, n int) { db.Exec("UPDATE t SET n = $1", n+1) }`, 0},
		{"go.sql-string-build", `func f(db *sql.DB) { db.Query("SELECT a " + "FROM t") }`, 0},
		// sqlx: the query follows the &dest pointer.
		{"go.sql-string-build", `func f(db *sqlx.DB, id string) { var u User; db.Get(&u, "SELECT * FROM t WHERE id = "+id) }`, 1},
		{"go.sql-string-build", `func f(db *sqlx.DB, id string) { var us []User; db.Select(&us, fmt.Sprintf("SELECT * FROM t WHERE id = %s", id)) }`, 1},
		{"go.sql-string-build", `func f(ctx context.Context, db *sqlx.DB, id string) { var u User; db.GetContext(ctx, &u, "SELECT * FROM t WHERE id = "+id) }`, 1},
		{"go.sql-string-build", `func f(db *sqlx.DB, id string) { var u User; db.Get(&u, "SELECT * FROM t WHERE id = $1", "u-"+id) }`, 0},
		// Get and Select that are not SQL.
		{"go.sql-string-build", `func f(h string) { http.Get(fmt.Sprintf("https://%s/x", h)) }`, 0},
		{"go.sql-string-build", `func f(c Cache, id int) { c.Get(fmt.Sprintf("user:%d", id)) }`, 0},
		{"go.sql-string-build", `func f(ctx context.Context, c Cache, id string) { c.Get(ctx, "user:"+id) }`, 0},
		{"go.insecure-skip-verify", `var c = &tls.Config{InsecureSkipVerify: true}`, 1},
		{"go.insecure-skip-verify", `var c = &tls.Config{InsecureSkipVerify: false}`, 0},
		{"go.weak-rand-token", `func newToken() int64 { return rand.Int63() }`, 1},
		{"go.weak-rand-token", `func jitter() int { return rand.Intn(100) }`, 0},
		{"go.shell-exec", `func f(c string) { exec.Command("sh", "-c", c).Run() }`, 1},
		{"go.shell-exec", `func f(ctx context.Context, c string) { exec.CommandContext(ctx, "bash", "-c", c).Run() }`, 1},
		{"go.shell-exec", `func f() { exec.Command("sh", "-c", "ls -la").Run() }`, 0},
		{"go.shell-exec", `func f(name string) { exec.Command("git", "log", name).Run() }`, 0},
		{"go.server-no-timeouts", `func f(h http.Handler) { http.ListenAndServe(":8080", h) }`, 1},
		{"go.server-no-timeouts", `var s = &http.Server{Addr: ":8080"}`, 1},
		{"go.server-no-timeouts", `var s = &http.Server{Addr: ":8080", ReadHeaderTimeout: 5}`, 0},
		{"go.unchecked-rows-err", `func f(db *sql.DB) { rows, _ := db.Query("SELECT 1"); for rows.Next() {} }`, 1},
		{"go.unchecked-rows-err", `func f(db *sql.DB) error { rows, _ := db.Query("SELECT 1"); for rows.Next() {}; return rows.Err() }`, 0},
	} {
		t.Run(tc.check, func(t *testing.T) {
			in := input(t, []string{"go"}, map[string]string{"p.go": goSrc(tc.body), "p_test.go": goSrc(tc.body)})
			if got := run(t, tc.check, in); len(got) != tc.want {
				t.Fatalf("%s: got %d findings %v, want %d", tc.body, len(got), lines(got), tc.want)
			}
		})
	}
	// Not a Go project: the checks do not apply.
	in := input(t, []string{"typescript"}, map[string]string{"p.go": goSrc(`var c = &tls.Config{InsecureSkipVerify: true}`)})
	if got := run(t, "go.insecure-skip-verify", in); len(got) != 0 {
		t.Fatalf("ran without the go pack: %v", got)
	}
}

func TestCoreChecks(t *testing.T) {
	ts := []string{"typescript"}
	for _, tc := range []struct {
		name  string
		check string
		files map[string]string
		want  int
	}{
		{"secret in source", "security.hardcoded-secret", map[string]string{"a.ts": "const dbPassword = '" + fakePass + "'\n"}, 1},
		{"secret placeholder", "security.hardcoded-secret", map[string]string{"a.ts": "const dbPassword = process.env.DB_PASSWORD\n"}, 0},
		{"env committed", "security.env-file-committed", map[string]string{".env": "A=1\n", ".env.example": "A=\n"}, 1},
		{"env ignored", "security.env-file-committed", map[string]string{".env": "A=1\n", ".gitignore": ".env\n"}, 0},
		{"env example missing", "security.missing-env-example", map[string]string{"a.ts": "process.env.PORT\n"}, 1},
		{"env example present", "security.missing-env-example", map[string]string{"a.ts": "process.env.PORT\n", ".env.example": "PORT=\n"}, 0},
		{"no lockfile", "security.missing-lockfile", map[string]string{"package.json": `{"dependencies": {"x": "1"}}`}, 1},
		{"lockfile", "security.missing-lockfile", map[string]string{"package.json": `{"dependencies": {"x": "1"}}`, "pnpm-lock.yaml": ""}, 0},
		{"cors any+creds", "security.cors-wildcard-credentials", map[string]string{"s.ts": "cors({ origin: '*', credentials: true })\n"}, 1},
		{"cors list", "security.cors-wildcard-credentials", map[string]string{"s.ts": "cors({ origin: allowed, credentials: true })\n"}, 0},
		{"jwt literal", "security.weak-jwt", map[string]string{"a.ts": "jwt.sign(p, 'x')\n"}, 1},
		{"jwt env", "security.weak-jwt", map[string]string{"a.ts": "jwt.sign(p, process.env.KEY!, { algorithm: 'HS256' })\n"}, 0},
		{"cursorrules", "ai.legacy-cursorrules", map[string]string{".cursorrules": "Use TS.\n"}, 1},
		{"cursor rules dir", "ai.legacy-cursorrules", map[string]string{".cursor/rules/ts.mdc": "Use TS.\n", "AGENTS.md": "x"}, 0},
		{"no claude.md", "ai.missing-claude-md", map[string]string{"a.ts": ""}, 1},
		{"bloated", "ai.bloated-config", map[string]string{"CLAUDE.md": string(make([]byte, 0)) + repeat("- rule\n", 201)}, 1},
		{"no hooks", "ai.no-hooks", map[string]string{".claude/settings.json": `{"permissions": {}}`}, 1},
		{"secret hook", "ai.no-secret-hook", map[string]string{".claude/settings.json": `{"hooks": {"PreToolUse": [{"hooks": [{"type": "command", "command": "gitleaks protect --staged"}]}]}}`}, 0},
		{"test command", "ai.no-test-command", map[string]string{"CLAUDE.md": "- Run `pnpm test` first.\n"}, 0},
		{"no tests", "quality.no-tests", map[string]string{"a.ts": "x"}, 1},
		{"has tests", "quality.no-tests", map[string]string{"a.ts": "x", "a.test.ts": "x"}, 0},
		{"low test ratio", "quality.low-test-ratio", lowRatio(), 1},
		{"py env example missing", "security.missing-env-example", map[string]string{"app.py": "import os\nKEY = os.environ[\"KEY\"]\n"}, 1},
		{"py unpinned requirements", "security.missing-lockfile", map[string]string{"requirements.txt": "flask>=3\n"}, 1},
		{"py pinned requirements", "security.missing-lockfile", map[string]string{"requirements.txt": "flask==3.0.3\n"}, 0},
		{"py uv.lock", "security.missing-lockfile", map[string]string{"pyproject.toml": "[project]\nname='a'\ndependencies=['fastapi']\n", "uv.lock": ""}, 0},
		{"py no lock", "security.missing-lockfile", map[string]string{"pyproject.toml": "[project]\nname='a'\ndependencies=['fastapi']\n"}, 1},
		{"fastapi cors", "security.cors-wildcard-credentials", map[string]string{"main.py": "app.add_middleware(CORSMiddleware, allow_origins=[\"*\"], allow_credentials=True)\n"}, 1},
		{"django cors", "security.cors-wildcard-credentials", map[string]string{"settings.py": "CORS_ALLOW_ALL_ORIGINS = True\nCORS_ALLOW_CREDENTIALS = True\n"}, 1},
		{"fastapi cors list", "security.cors-wildcard-credentials", map[string]string{"main.py": "app.add_middleware(CORSMiddleware, allow_origins=settings.origins, allow_credentials=True)\n"}, 0},
		{"py jwt literal", "security.weak-jwt", map[string]string{"auth.py": "token = jwt.encode(payload, \"secret\", algorithm=\"HS256\")\n"}, 1},
		{"py jwt unverified", "security.weak-jwt", map[string]string{"auth.py": "jwt.decode(token, options={\"verify_signature\": False})\n"}, 1},
		{"py jwt env", "security.weak-jwt", map[string]string{"auth.py": "jwt.encode(payload, settings.jwt_key, algorithm=\"HS256\")\n"}, 0},
		{"py no tests", "quality.no-tests", map[string]string{"app.py": "x"}, 1},
		{"py tests", "quality.no-tests", map[string]string{"app/main.py": "x", "app/test_main.py": "x"}, 0},
		{"has ci", "quality.no-ci", map[string]string{".github/workflows/ci.yml": "on: push"}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := run(t, tc.check, input(t, ts, tc.files)); len(got) != tc.want {
				t.Fatalf("got %d findings %+v, want %d", len(got), got, tc.want)
			}
		})
	}
}

func TestSecretFindingsNeverCarryValues(t *testing.T) {
	in := input(t, []string{"typescript"}, map[string]string{"a.ts": "const dbPassword = '" + fakePass + "'\n", "x.test.ts": "const dbPassword = '" + fakePass + "'\n"})
	fs := run(t, "security.hardcoded-secret", in)
	if len(fs) != 2 {
		t.Fatalf("got %+v", fs)
	}
	for _, f := range fs {
		if contains(f.Message, fakePass[:4]) || contains(f.Fix, fakePass[:4]) {
			t.Fatalf("secret leaked into the report: %+v", f)
		}
	}
	if fs[0].Confidence != 0.6 || fs[1].Severity != audit.Low {
		t.Fatalf("generic rule confidence or test-file severity wrong: %+v", fs)
	}
}

func TestStaleConfig(t *testing.T) {
	in := input(t, []string{"typescript"}, map[string]string{"a.ts": ""})
	in.Facets = detect.Facets{"orm": {"prisma"}}
	in.State = &state.State{Packs: []detect.PackRef{{ID: "typescript"}}, Facets: detect.Facets{"orm": {"drizzle"}}}
	if got := run(t, "ai.stale-config", in); len(got) != 1 || !contains(got[0].Message, "orm changed") {
		t.Fatalf("got %+v", got)
	}
	in.State.Facets = in.Facets
	if got := run(t, "ai.stale-config", in); len(got) != 0 {
		t.Fatalf("got %+v", got)
	}
}

// fakePass is assembled so no flaggable literal is committed.
var fakePass = "Wq7Lm2X" + "k9Rt4Vb"

func repeat(s string, n int) string {
	out := ""
	for range n {
		out += s
	}
	return out
}

func contains(s, sub string) bool {
	return len(sub) == 0 || (len(s) >= len(sub) && (s[:len(sub)] == sub || contains(s[1:], sub)))
}

func lowRatio() map[string]string {
	m := map[string]string{"a.test.ts": "x"}
	for _, n := range []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k"} {
		m["src/"+n+".ts"] = "x"
	}
	return m
}
