package secrets

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// Planted values are assembled at runtime so this file never contains a
// literal that secret scanners (gitleaks, GitHub push protection) flag.
func j(parts ...string) string { return strings.Join(parts, "") }

var planted = []struct {
	rule string
	file string
	line string
}{
	{"aws-access-key", "config.ts", `const id = "` + j("AKIA", "Q3ZJ7W2KXN4RT5PL") + `"`},
	{"aws-secret-key", "config.py", `aws_secret_access_key = "` + j("q8Lw2R+9vTz", "K3mN/pX7cYh4sD1fG6jB0aE5uWAb3") + `"`},
	{"gcp-api-key", "maps.js", `key: "` + j("AIza", "SyD8kq2Lm9Xw3Rt5Yp7Vn1Bc4Hf6Jg0Zs12") + `",`},
	{"github-token", "ci.sh", `GH=` + j("ghp_", "R7tK2mQ9wX4zL8nB3vC6yH1dF5gJ0sPaE2uT")},
	{"gitlab-token", "deploy.sh", `TOKEN=` + j("glpat-", "Xq7Rk2Lm9Wt4Zp8Nb3Vc")},
	{"stripe-key", "pay.ts", `stripe(` + "'" + j("sk_", "live_", "51Hq8Rk2Lm9Wt4Zp8Nb3VcYx7Q") + "'" + `)`},
	{"slack-token", "bot.go", `token := "` + j("xoxb-", "2847561039-4829173650-Rk2Lm9Wt4Zp8") + `"`},
	{"slack-webhook", "notify.ts", `fetch("` + j("https://hooks.slack.com/services/", "T0A1B2C3D/B4E5F6G7H/", "Rk2Lm9Wt4Zp8Nb3VcYx7Qa1s") + `")`},
	{"openai-key", "ai.ts", `apiKey: "` + j("sk-proj-", "Rk2Lm9Wt4Zp8Nb3VcYx7", "T3Blbk", "FJ", "Qa1sDf5Gh9Jk3Lz7Xc2V") + `"`},
	{"anthropic-key", "claude.py", `client = Anthropic(api_key="` + j("sk-ant-", "api03-", strings.Repeat("Rk2Lm9Wt4Zp8Nb3VcYx7Q", 4), "-AA") + `")`},
	{"sendgrid-key", "mail.ts", `const k = "` + j("SG.", "Rk2Lm9Wt4Zp8Nb3VcYx7Qa", ".", "Rk2Lm9Wt4Zp8Nb3VcYx7Qa1sDf5Gh9Jk3Lz7Xc2VbN4") + `"`},
	{"npm-token", ".npmrc", `//registry.npmjs.org/:_authToken=` + j("npm_", "Rk2Lm9Wt4Zp8Nb3VcYx7Qa1sDf5Gh9Jk3Lz7")},
	{"private-key", "key.pem", j("-----BEGIN ", "RSA PRIVATE", " KEY-----")},
	{"jwt", "auth.test.ts", `const t = "` + j("eyJ", "hbGciOiJIUzI1NiJ9", ".", "eyJ", "zdWIiOiIxMjM0NTY3ODkwIn0", ".", "Qa1sDf5Gh9Jk3Lz7Xc2VbN4m") + `"`},
	{"database-url", "db.go", `dsn := "` + j("postgres://app:", "Wt4Zp8Nb3VcY", "@db.internal:5432/app") + `"`},
	{"generic-assignment", "server.go", `jwtSecret := "` + j("my-super-", "secret-jwt-key") + `"`},
	{"generic-assignment", "app.ts", `const DB_PASSWORD = "` + j("SuperSecret", "123!") + `"`},
	{"dotenv-assignment", "deploy/prod.cfg", `API_KEY=` + j("Rk2Lm9Wt4Zp8", "Nb3VcYx7")},
}

func TestPlantedSecretsAreFound(t *testing.T) {
	s := New()
	rules := map[string]bool{}
	for _, p := range planted {
		t.Run(p.rule+"/"+p.file, func(t *testing.T) {
			got := s.ScanFile(p.file, []byte("// header\n"+p.line+"\n"))
			if len(got) != 1 {
				t.Fatalf("want exactly one finding, got %v", got)
			}
			if got[0].RuleID != p.rule || got[0].Line != 2 {
				t.Fatalf("got %s at line %d, want %s at line 2", got[0].RuleID, got[0].Line, p.rule)
			}
			if strings.Count(got[0].Redacted, "*") < 8 || len(got[0].Redacted) > 12 {
				t.Fatalf("finding is not redacted: %q", got[0].Redacted)
			}
		})
		rules[p.rule] = true
	}
	if len(rules) < 15 {
		t.Fatalf("corpus covers %d distinct rules, want >= 15", len(rules))
	}
}

func TestURLWithCredentialsIsStillASecret(t *testing.T) {
	line := `secretURL := "https://deploy:` + j("Rk2Lm9Wt4", "Zp8Nb3VcYx7") + `@hooks.internal.dev/x"`
	if got := New().ScanFile("x.go", []byte(line)); len(got) != 1 {
		t.Fatalf("got %v", got)
	}
}

func TestNotSecrets(t *testing.T) {
	lines := []string{
		`const password = process.env.DB_PASSWORD`,
		`password: "password"`,
		`secret := os.Getenv("JWT_SECRET")`,
		`JWT_SECRET=change-me-to-a-long-random-string`,
		`DATABASE_URL=postgres://postgres:postgres@localhost:5432/app`,
		`url: "postgres://user:${DB_PASSWORD}@db:5432/app"`,
		`const tokenHeader = "Authorization"`,
		`aws_access_key_id = ` + j("AKIA", "IOSFODNN7EXAMPLE"),
		`apiKey: "<your-api-key>"`,
		`token = "xxxxxxxxxxxxxxxx"`,
		`password = "********"`,
		`label := "Enter your password to continue"`,
		`const refreshTokenTTL = 7 * 24 * time.Hour`,
		`placeholder="sk_test_1234"`,
		`DB_PASSWORD=$DB_PASSWORD_FROM_VAULT`,
		`const line = "secret: ` + j("Rk2Lm9Wt4", "Zp8Nb3VcYx7") + `" // ` + InlineAllow,
		// Found by running SeniorKit on its own repository (S6-T10).
		`	TokenURL: "https://github.com/login/oauth/access_token",`,
		`  apiKeys: '/api-keys',`,
		`        autoComplete={mode === 'login' ? 'current-password' : 'new-password'}`,
		`token_path = "./config/tokens.json"`,
	}
	s := New()
	for _, l := range lines {
		if got := s.ScanFile("x.ts", []byte(l)); len(got) != 0 {
			t.Errorf("false positive on %q: %v", l, got)
		}
	}
}

func TestSkippedFiles(t *testing.T) {
	s := New()
	key := `const id = "` + j("AKIA", "Q3ZJ7W2KXN4RT5PL") + `"`
	for _, f := range []string{".env", ".env.local", "web/.env.production"} {
		if got := s.ScanFile(f, []byte(key)); len(got) != 0 {
			t.Errorf("%s should be skipped, got %v", f, got)
		}
	}
	// Generated files get the provider rules only: a real key is found, the
	// noisy generic rules stay off.
	generic := `password = "Zq8!vR2#kL9@pW4"`
	for _, f := range []string{"package-lock.json", "go.sum", "app.min.js", "dist/app.js.map", "pnpm-lock.yaml"} {
		if got := s.ScanFile(f, []byte(key)); len(got) != 1 || got[0].RuleID != "aws-access-key" {
			t.Errorf("%s: provider key not found, got %v", f, got)
		}
		if got := s.ScanFile(f, []byte(generic)); len(got) != 0 {
			t.Errorf("%s: generic rule ran on a generated file, got %v", f, got)
		}
	}
	if got := s.ScanFile(".env.example", []byte(key)); len(got) != 1 {
		t.Errorf(".env.example must be scanned, got %v", got)
	}
	if got := s.ScanFile("blob.bin", []byte("\x00\x01"+key)); len(got) != 0 {
		t.Errorf("binary content should be skipped, got %v", got)
	}
}

func TestIsEnvFile(t *testing.T) {
	for p, want := range map[string]bool{
		".env": true, ".env.local": true, "a/.env.production": true,
		".env.example": false, ".env.sample": false, "env.go": false, ".envrc": false,
	} {
		if got := IsEnvFile(p); got != want {
			t.Errorf("IsEnvFile(%q) = %v, want %v", p, got, want)
		}
	}
}

func TestScanCommandUsesProviderRulesOnly(t *testing.T) {
	s := New()
	if got := s.ScanCommand(`curl -H "Authorization: Bearer ` + j("ghp_", "R7tK2mQ9wX4zL8nB3vC6yH1dF5gJ0sPaE2uT") + `" https://api.github.com`); len(got) != 1 || got[0].Line != 0 {
		t.Fatalf("want one provider finding without a line, got %v", got)
	}
	if got := s.ScanCommand(`export DB_PASSWORD=` + j("Rk2Lm9Wt4Zp8", "Nb3VcYx7")); len(got) != 0 {
		t.Fatalf("generic rules must not apply to commands, got %v", got)
	}
}

func TestAllowlist(t *testing.T) {
	root := t.TempDir()
	write(t, root, AllowFile, "allow:\n  - path: \"docs/**\"\n    reason: examples in docs\n  - path: \"**/*.test.ts\"\n    rule: jwt\n    reason: fixture tokens\n")
	s, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	key := []byte(`k = "` + j("AKIA", "Q3ZJ7W2KXN4RT5PL") + `"`)
	jwt := []byte(`t = "` + j("eyJ", "hbGciOiJIUzI1NiJ9", ".", "eyJ", "zdWIiOiIxMjM0NTY3ODkwIn0", ".", "Qa1sDf5Gh9Jk3Lz7Xc2VbN4m") + `"`)
	if got := s.ScanFile("docs/guide.md", key); len(got) != 0 {
		t.Errorf("docs/** is allowed, got %v", got)
	}
	if got := s.ScanFile("src/a.test.ts", jwt); len(got) != 0 {
		t.Errorf("jwt in tests is allowed, got %v", got)
	}
	if got := s.ScanFile("src/a.test.ts", key); len(got) != 1 {
		t.Errorf("only the jwt rule is allowed in tests, got %v", got)
	}

	write(t, root, AllowFile, "allow:\n  - path: \"docs/**\"\n")
	if _, err := Load(root); err == nil || !strings.Contains(err.Error(), "reason") {
		t.Fatalf("an entry without a reason must be rejected, got %v", err)
	}
}

// The clean fixtures are realistic projects: any finding there is a false
// positive.
func TestCleanFixturesHaveNoFindings(t *testing.T) {
	root := filepath.Join("..", "..", "..", "testdata", "fixtures")
	s := New()
	n := 0
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.Contains(p, "-vuln") {
			return err
		}
		data, err := os.ReadFile(p) //nolint:gosec // test fixture
		if err != nil {
			return err
		}
		n++
		rel, _ := filepath.Rel(root, p)
		for _, f := range s.ScanFile(filepath.ToSlash(rel), data) {
			t.Errorf("false positive: %s", f)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if n < 20 {
		t.Fatalf("scanned only %d fixture files", n)
	}
}

func TestScanSpeed(t *testing.T) {
	if testing.Short() || raceEnabled {
		t.Skip("timing test: run without -short and -race")
	}
	// A typical 150-line source file where one line in ten mentions a
	// keyword (token, key, password) and so reaches the regexes.
	var b strings.Builder
	for i := range 150 {
		if i%10 == 0 {
			fmt.Fprintf(&b, "  const token%d = req.headers.get('authorization') ?? options.apiKey\n", i)
			continue
		}
		fmt.Fprintf(&b, "  const value%d = await fetchItems({ page: %d, limit: 50, sort: 'createdAt' })\n", i, i)
	}
	file := []byte(b.String())
	s := New()
	// Best of three: other test packages share the CPU, so one run can be slow.
	best := time.Hour
	for range 3 {
		start := time.Now()
		for i := range 1000 {
			s.ScanFile(fmt.Sprintf("src/f%d.ts", i), file)
		}
		best = min(best, time.Since(start))
	}
	// The 200ms budget is checked on Linux; hosted macOS and Windows
	// runners are slower and noisier.
	budget := 200 * time.Millisecond
	if runtime.GOOS != "linux" {
		budget = 500 * time.Millisecond
	}
	if best > budget {
		t.Fatalf("1000 files took %s, want < %s", best, budget)
	}
}

func write(t *testing.T, root, rel, content string) {
	t.Helper()
	p := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// A project that ignores .env.local commits .env and .env.<name> as
// secret-free defaults (Symfony, Next.js, Vite): only .local files are
// private, and the committed defaults are scanned for secrets.
func TestIsLocalEnvFileFollowsTheProjectConvention(t *testing.T) {
	for _, tt := range []struct {
		gitignore string
		local     []string
		committed []string
	}{
		{"", []string{".env", ".env.dev", ".env.local"}, nil},
		{"/.env.local\n/.env.local.php\n/.env.*.local\n", []string{".env.local", ".env.local.php", ".env.prod.local"}, []string{".env", ".env.dev", ".env.test"}},
		{".env*.local\n", []string{".env.local", ".env.development.local"}, []string{".env", ".env.production"}},
		{"*.local\n", []string{".env.local"}, []string{".env"}},
		{".env\n.env.*\n!.env.example\n", []string{".env", ".env.local"}, nil},
	} {
		root := t.TempDir()
		if err := os.WriteFile(filepath.Join(root, ".gitignore"), []byte(tt.gitignore), 0o600); err != nil {
			t.Fatal(err)
		}
		sc, err := Load(root)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range tt.local {
			if !sc.IsLocalEnvFile(f) {
				t.Errorf("gitignore %q: %s should be local", tt.gitignore, f)
			}
		}
		for _, f := range tt.committed {
			if sc.IsLocalEnvFile(f) {
				t.Errorf("gitignore %q: %s should be a committed default", tt.gitignore, f)
			}
			if len(sc.ScanFile(f, []byte("STRIPE_KEY=sk_"+"live_51HxQ2aB3cD4eF5gH6iJ7kL8m\n"))) == 0 {
				t.Errorf("gitignore %q: committed %s is not scanned for secrets", tt.gitignore, f)
			}
			// Throwaway development values (Symfony's generated APP_SECRET) are not leaks.
			generic := len(sc.ScanFile(f, []byte("APP_SECRET=65d7eb2616e763ef"+"53bd8dca4825d7d9\n"))) > 0
			if dev := devEnvFiles[f]; generic == dev {
				t.Errorf("gitignore %q: %s generic secret reported = %v", tt.gitignore, f, generic)
			}
		}
	}
}

// Skill docs show insecure code on purpose: variable-name heuristics do not
// apply there, but a real provider key is still reported.
func TestSkillDocsUseProviderRulesOnly(t *testing.T) {
	sc, err := Load(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	doc := []byte("Bad:\n\n```go\npassword := \"hunter2-very-secret-value\"\napiKey := \"abcd1234efgh5678ijkl\"\n```\n")
	for _, p := range []string{".claude/skills/golang-security/references/secrets.md", "apps/api/.agents/skills/x/SKILL.md"} {
		if got := sc.ScanFile(p, doc); len(got) != 0 {
			t.Errorf("%s: %v", p, got)
		}
	}
	if got := sc.ScanFile("docs/secrets.md", doc); len(got) == 0 {
		t.Error("the same text outside a skill folder is still reported")
	}
	key := []byte("token: " + "sk_live_" + "51Mabcdefghijklmnopqrstuvwxyz0123456789ABCD\n")
	if got := sc.ScanFile(".claude/skills/pay/SKILL.md", key); len(got) == 0 {
		t.Error("a provider key in a skill doc must be reported")
	}
	if got := sc.ScanFile(".claude/skills/pay/run.sh", doc); len(got) == 0 {
		t.Error("only Markdown is documentation")
	}
}

// A secret past the first window of a long line (minified code) is found,
// once, also when it straddles two windows.
func TestLongLineWindows(t *testing.T) {
	s := New()
	tok := j("ghp_", "A1b2C3d4E5f6G7h8I9j0K1l2M3n4O5p6Q7r8")
	for _, pad := range []int{17 << 10, maxLine - lineOverlap - 10, maxLine - 20, 40 << 10} {
		line := strings.Repeat("x", pad) + ` "` + tok + `" ` + strings.Repeat("y", 1000)
		got := s.ScanFile("bundle.min.js", []byte(line))
		if len(got) != 1 || got[0].RuleID != "github-token" {
			t.Errorf("padding %d: got %v", pad, got)
		}
	}
}
