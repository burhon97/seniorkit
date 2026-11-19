// Package checks holds the built-in audit checks: AI setup, cross-stack
// security, quality, and Go AST checks. Stack-specific pattern checks are
// declared in the packs instead (see audit/declarative).
package checks

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/burhon97/senior-kit/cli/internal/audit"
	"github.com/burhon97/senior-kit/cli/internal/secrets"
)

// MaxConfigLines is where CLAUDE.md or AGENTS.md starts to dilute itself.
const MaxConfigLines = 200

// codeFiles are the source files the cross-stack checks read.
var codeFiles = []string{"**/*.go", "**/*.ts", "**/*.tsx", "**/*.vue", "**/*.svelte", "**/*.js", "**/*.jsx", "**/*.mjs", "**/*.cjs", "**/*.py", "**/*.java", "**/*.c", "**/*.h", "**/*.cpp", "**/*.cc", "**/*.cxx", "**/*.hpp", "**/*.hh", "**/*.hxx", "**/*.cs", "**/*.rs", "**/*.php", "**/*.kt", "**/*.kts", "**/*.swift", "**/*.m", "**/*.mm", "**/*.dart", "**/*.sh", "**/*.bash", "**/*.zsh", "**/*.ps1", "**/*.psm1", "**/*.bats", "**/*.sol"}

// Builtin returns every built-in check.
func Builtin() []*audit.Check {
	return slices.Concat(aiSetup(), security(), quality(), goChecks())
}

func anyPack(in *audit.Input) bool { return len(in.Packs) > 0 }

func once(c *audit.Check, fire func(*audit.Input) bool) *audit.Check {
	c.Run = func(_ context.Context, in *audit.Input) ([]audit.Finding, error) {
		if fire(in) {
			return []audit.Finding{c.Finding("", 0)}, nil
		}
		return nil, nil
	}
	return c
}

func lineCount(in *audit.Input, f string) int {
	data, err := in.Index.Read(f, 0)
	if err != nil {
		return 0
	}
	return strings.Count(string(data), "\n")
}

// hookFiles hold the agent hooks: Claude Code's settings and Codex's hooks
// file share one layout.
var hookFiles = []string{".claude/settings.json", ".codex/hooks.json"}

// usesCodex reports a project set up for Codex rather than (or as well as)
// Claude Code.
func usesCodex(in *audit.Input) bool {
	return in.Index.Has(".codex/hooks.json") || len(in.Index.Glob(".codex/agents/*.toml")) > 0
}

// rulesFiles are the rules files the agents of this project load.
func rulesFiles(in *audit.Input) []string {
	var out []string
	for _, f := range []string{"CLAUDE.md", "AGENTS.md"} {
		if in.Index.Has(f) {
			out = append(out, f)
		}
	}
	return out
}

// settingsHooks returns the hook commands in the agent hook files, and
// whether any exists.
func settingsHooks(in *audit.Input) ([]string, bool) {
	var cmds []string
	found := false
	for _, f := range hookFiles {
		c, ok := hookCommands(in, f)
		cmds = append(cmds, c...)
		found = found || ok
	}
	return cmds, found
}

func hookCommands(in *audit.Input, file string) ([]string, bool) {
	data, err := in.Index.Read(file, 0)
	if err != nil {
		return nil, false
	}
	var doc struct {
		Hooks map[string][]struct {
			Hooks []struct {
				Command string `json:"command"`
			} `json:"hooks"`
		} `json:"hooks"`
	}
	if json.Unmarshal(data, &doc) != nil {
		return nil, true
	}
	var cmds []string
	for _, ev := range slices.Sorted(maps.Keys(doc.Hooks)) {
		for _, g := range doc.Hooks[ev] {
			for _, h := range g.Hooks {
				cmds = append(cmds, h.Command)
			}
		}
	}
	return cmds, true
}

var (
	testCommandRe = regexp.MustCompile("`[^`\n]*\\b(test|vitest|jest|pytest|playwright)\\b[^`\n]*`")
	secretHookRe  = regexp.MustCompile(`seniorkit hook secret-scan|gitleaks|trufflehog|detect-secrets|ggshield`)
)

func aiSetup() []*audit.Check {
	meta := func(id string, sev audit.Severity, title, fix string) audit.Meta {
		return audit.Meta{ID: id, Category: audit.AISetup, Severity: sev, Confidence: 1, Title: title, Fix: fix, Source: "core"}
	}
	bloated := &audit.Check{Meta: meta("ai.bloated-config", audit.Medium,
		fmt.Sprintf("AI config file is longer than %d lines", MaxConfigLines),
		"Keep CLAUDE.md and AGENTS.md short and specific; move reference material into skills or docs the agent can open on demand."),
		Applies: anyPack}
	bloated.Run = func(_ context.Context, in *audit.Input) ([]audit.Finding, error) {
		var out []audit.Finding
		for _, f := range []string{"CLAUDE.md", "AGENTS.md"} {
			if n := lineCount(in, f); n > MaxConfigLines {
				out = append(out, bloated.FindingMsg(f, 0, fmt.Sprintf("%s has %d lines (budget %d)", f, n, MaxConfigLines)))
			}
		}
		return out, nil
	}

	stale := &audit.Check{Meta: meta("ai.stale-config", audit.Low,
		"AI config is out of date with the detected stack",
		"Run `seniorkit update` to refresh the rules for the current stack."),
		Applies: func(in *audit.Input) bool { return in.State != nil && len(in.State.Packs) > 0 }}
	stale.Run = func(_ context.Context, in *audit.Input) ([]audit.Finding, error) {
		var changed []string
		for _, k := range slices.Sorted(maps.Keys(mergeKeys(in.State.Facets, in.Facets))) {
			if !slices.Equal(in.State.Facets[k], in.Facets[k]) {
				changed = append(changed, k)
			}
		}
		if len(changed) == 0 {
			return nil, nil
		}
		return []audit.Finding{stale.FindingMsg(".seniorkit/state.json", 0, stale.Title+": "+strings.Join(changed, ", ")+" changed")}, nil
	}

	cursorrules := &audit.Check{Meta: meta("ai.legacy-cursorrules", audit.Low,
		"Deprecated .cursorrules file",
		"Move its rules into AGENTS.md, which Cursor, Codex, and Claude Code users share, or into .cursor/rules/; then delete .cursorrules.")}
	cursorrules.Run = func(_ context.Context, in *audit.Input) ([]audit.Finding, error) {
		if in.Index.Has(".cursorrules") {
			return []audit.Finding{cursorrules.Finding(".cursorrules", 0)}, nil
		}
		return nil, nil
	}

	return []*audit.Check{
		cursorrules,
		once(&audit.Check{Meta: meta("ai.missing-claude-md", audit.High, "No CLAUDE.md: Claude Code has no project rules",
			"Run `seniorkit init` to generate a stack-specific CLAUDE.md. A project set up for Codex only needs AGENTS.md."),
			Applies: func(in *audit.Input) bool { return anyPack(in) && !usesCodex(in) }},
			func(in *audit.Input) bool { return !in.Index.Has("CLAUDE.md") }),
		once(&audit.Check{Meta: meta("ai.missing-agents-md", audit.Low, "No AGENTS.md: Codex and other agents have no project rules",
			"Run `seniorkit init` to generate AGENTS.md from the same rules."), Applies: anyPack},
			func(in *audit.Input) bool { return !in.Index.Has("AGENTS.md") }),
		bloated,
		once(&audit.Check{Meta: meta("ai.no-hooks", audit.High, "No Claude Code or Codex hooks enforce the rules",
			"Run `seniorkit init` to add hooks that block secrets and failing checks before a commit."), Applies: anyPack},
			func(in *audit.Input) bool { cmds, _ := settingsHooks(in); return len(cmds) == 0 }),
		once(&audit.Check{Meta: meta("ai.no-secret-hook", audit.Medium, "The agent hooks do not scan for secrets",
			"Add the `seniorkit hook secret-scan` PreToolUse hook (run `seniorkit update`), or another secret scanner."),
			Applies: func(in *audit.Input) bool { cmds, _ := settingsHooks(in); return anyPack(in) && len(cmds) > 0 }},
			func(in *audit.Input) bool {
				cmds, _ := settingsHooks(in)
				return !slices.ContainsFunc(cmds, secretHookRe.MatchString)
			}),
		once(&audit.Check{Meta: meta("ai.no-test-command", audit.Low, "The rules file does not say how to run the tests",
			"Add a test runner and a `test` script, then run `seniorkit update` to document the command (or document it yourself, e.g. `pnpm test`), so the agent can verify its changes."),
			Applies: func(in *audit.Input) bool { return anyPack(in) && len(rulesFiles(in)) > 0 }},
			func(in *audit.Input) bool {
				return !slices.ContainsFunc(rulesFiles(in), func(f string) bool { return audit.Contains(in.Index, f, testCommandRe) })
			}),
		stale,
	}
}

func mergeKeys(a, b map[string][]string) map[string][]string {
	m := maps.Clone(a)
	if m == nil {
		m = map[string][]string{}
	}
	maps.Copy(m, b)
	return m
}

var (
	envReadRe   = regexp.MustCompile(`process\.env\.|import\.meta\.env\.|os\.Getenv\(|os\.LookupEnv\(|os\.environ\b|os\.getenv\(|System\.getenv\(|Environment\.GetEnvironmentVariable\(|(?:^|[^\w.])env::var(?:_os)?\(|dotenvy::var\(|\$_ENV\[|Environment\.get\(|Platform\.environment\[|ProcessInfo\.processInfo\.environment\[|(?:^|[^\w.>$:])env\(\s*['"]|(?:^|[^\w.])(?:secure_)?getenv\(`)
	corsAnyRe   = regexp.MustCompile(`(?i)origin["']?\s*:\s*["']\*["']|Access-Control-Allow-Origin["']?\s*,\s*["']\*["']|Allow(?:ed)?Origins:\s*\[\]string\{\s*"\*"|allow_origins\s*=\s*\[\s*["']\*["']|CORS_(?:ORIGIN|ALLOW)_ALL(?:_ORIGINS)?\s*=\s*True`)
	corsCredsRe = regexp.MustCompile(`(?i)credentials["']?\s*:\s*true|Allow-Credentials["']?\s*,\s*["']true|AllowCredentials:\s*true|allow_credentials\s*=\s*True|CORS_ALLOW_CREDENTIALS\s*=\s*True`)
	// seniorkit-ignore security.weak-jwt: this is the check's own pattern, not a JWT call.
	weakJWTRe     = regexp.MustCompile("jwt\\.(?:sign|verify)\\([^,()]+,\\s*[\"'`][^\"'`]{0,64}[\"'`]|algorithms\\s*:\\s*\\[[^\\]]*[\"']none[\"']|SigningMethodNone|UnsafeAllowNoneSignatureType|SignedString\\(\\[\\]byte\\(\"|jwt\\.encode\\([^,()]+,\\s*[\"'][^\"']{0,64}[\"']|algorithms\\s*=\\s*\\[[^\\]]*[\"']none[\"']|[\"']verify_signature[\"']\\s*:\\s*False")
	envExampleRe  = []string{".env.example", ".env.sample", ".env.template"}
	lockfiles     = []string{"package-lock.json", "pnpm-lock.yaml", "yarn.lock", "bun.lock", "bun.lockb", "npm-shrinkwrap.json"}
	pyLockfiles   = []string{"uv.lock", "poetry.lock", "pdm.lock", "Pipfile.lock"}
	ciFiles       = []string{".github/workflows/*.yml", ".github/workflows/*.yaml", ".gitlab-ci.yml", ".circleci/config.yml", "azure-pipelines.yml", "bitbucket-pipelines.yml", "Jenkinsfile"}
	sourceExclude = []string{"**/*.d.ts", "**/*.config.*", "**/*.min.js"}
)

func security() []*audit.Check {
	meta := func(id string, sev audit.Severity, conf float64, title, fix string) audit.Meta {
		return audit.Meta{ID: id, Category: audit.Security, Severity: sev, Confidence: conf, Title: title, Fix: fix, Source: "core"}
	}

	secret := &audit.Check{Meta: meta("security.hardcoded-secret", audit.High, 0.9, "Hardcoded secret",
		"Move the value to an environment variable, add the name to .env.example, and rotate the exposed credential.")}
	secret.Run = func(ctx context.Context, in *audit.Input) ([]audit.Finding, error) {
		sc, err := secrets.Load(in.Root)
		if err != nil {
			return nil, err
		}
		generic := map[string]bool{}
		for _, r := range secrets.Rules {
			generic[r.ID] = r.Generic
		}
		var out []audit.Finding
		for _, f := range in.Index.Files() {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			data, err := in.Index.Read(f.Path, 0)
			if err != nil {
				continue
			}
			for _, s := range sc.ScanFile(f.Path, data) {
				// The report never carries the value, not even redacted.
				fd := secret.FindingMsg(f.Path, s.Line, "Hardcoded secret: "+s.Description)
				if generic[s.RuleID] {
					fd.Confidence = 0.6
				}
				if audit.IsTestFile(f.Path) {
					fd.Severity = audit.Low
				}
				out = append(out, fd)
			}
		}
		return out, nil
	}

	envFile := &audit.Check{Meta: meta("security.env-file-committed", audit.High, 1, "Local env file is not ignored by git",
		"Add `.env*` (with `!.env.example`) to .gitignore, remove the file from git history, and rotate its secrets.")}
	envFile.Run = func(_ context.Context, in *audit.Input) ([]audit.Finding, error) {
		sc, err := secrets.Load(in.Root)
		if err != nil {
			return nil, err
		}
		var out []audit.Finding
		for _, f := range in.Index.Files() { // the index already honors .gitignore
			if sc.IsLocalEnvFile(f.Path) {
				out = append(out, envFile.Finding(f.Path, 0))
			}
		}
		return out, nil
	}

	cors := &audit.Check{Meta: meta("security.cors-wildcard-credentials", audit.High, 0.8,
		"CORS allows any origin together with credentials",
		"Allow an explicit list of origins from configuration; never combine `*` (or a reflected origin) with credentials.")}
	cors.Run = func(ctx context.Context, in *audit.Input) ([]audit.Finding, error) {
		files := slices.DeleteFunc(audit.Files(in.Index, codeFiles, nil, false), func(f string) bool {
			return !audit.Contains(in.Index, f, corsCredsRe)
		})
		ms, err := audit.Grep(ctx, in.Index, files, corsAnyRe)
		return findings(cors, ms), err
	}

	jwt := &audit.Check{Meta: meta("security.weak-jwt", audit.High, 0.9, "JWT signed or verified with a literal secret or the `none` algorithm",
		"Load a long random signing key from the environment and pin the accepted algorithms (e.g. HS256 only).")}
	jwt.Run = func(ctx context.Context, in *audit.Input) ([]audit.Finding, error) {
		ms, err := audit.Grep(ctx, in.Index, audit.Files(in.Index, codeFiles, nil, false), weakJWTRe)
		return findings(jwt, ms), err
	}

	return []*audit.Check{
		secret,
		envFile,
		once(&audit.Check{Meta: meta("security.missing-env-example", audit.Low, 1,
			"Code reads environment variables but there is no .env.example",
			"Commit a .env.example that lists every variable with a placeholder value, never a real one."), Applies: anyPack},
			func(in *audit.Input) bool {
				// Each package needs an example, its own or the repository root's.
				if slices.ContainsFunc(envExampleRe, in.Index.Has) {
					return false
				}
				for _, s := range in.Scopes() {
					if slices.ContainsFunc(envExampleRe, s.Index.Has) {
						continue
					}
					for _, f := range audit.Files(s.Index, codeFiles, sourceExclude, false) {
						if audit.Contains(s.Index, f, envReadRe) {
							return true
						}
					}
				}
				return false
			}),
		once(&audit.Check{Meta: meta("security.missing-lockfile", audit.Medium, 1,
			"Dependencies are not locked",
			"Commit the lockfile (package-lock.json, pnpm-lock.yaml, yarn.lock, go.sum, uv.lock, or poetry.lock, or pinned requirements) so every install gets the audited versions."),
			Applies: anyPack},
			func(in *audit.Input) bool {
				// A workspace may share the root's lockfile (npm, pnpm, yarn).
				locked := func(s audit.Scope, f string) bool { return s.Index.Has(f) || in.Index.Has(f) }
				for _, s := range in.Scopes() {
					m := s.Index.Manifests
					if m.PackageJSON != nil && len(m.PackageJSON.Dependencies)+len(m.PackageJSON.DevDependencies) > 0 &&
						!slices.ContainsFunc(lockfiles, func(f string) bool { return locked(s, f) }) {
						return true
					}
					if m.GoMod != nil && len(m.GoMod.Requires) > 0 && !s.Index.Has("go.sum") {
						return true
					}
					if py := m.Python; py != nil && len(py.Deps)+len(py.DevDeps) > 0 && (!py.Requirements || !py.Pinned) &&
						!slices.ContainsFunc(pyLockfiles, func(f string) bool { return locked(s, f) }) {
						return true
					}
				}
				return false
			}),
		cors,
		jwt,
	}
}

func findings(c *audit.Check, ms []audit.Match) []audit.Finding {
	out := make([]audit.Finding, 0, len(ms))
	for _, m := range ms {
		out = append(out, c.Finding(m.File, m.Line))
	}
	return out
}

func quality() []*audit.Check {
	meta := func(id string, sev audit.Severity, title, fix string) audit.Meta {
		return audit.Meta{ID: id, Category: audit.Quality, Severity: sev, Confidence: 1, Title: title, Fix: fix, Source: "core"}
	}
	count := func(in *audit.Input) (src, tests int) {
		for _, f := range in.Index.Files() {
			if !audit.MatchAny(codeFiles, f.Path) || audit.MatchAny(sourceExclude, f.Path) {
				continue
			}
			if audit.IsTestFile(f.Path) {
				tests++
			} else {
				src++
			}
		}
		return src, tests
	}
	return []*audit.Check{
		once(&audit.Check{Meta: meta("quality.no-tests", audit.Medium, "No automated tests",
			"Add tests for the main behaviors, starting with input validation and authorization paths."), Applies: anyPack},
			func(in *audit.Input) bool { src, tests := count(in); return src > 0 && tests == 0 }),
		once(&audit.Check{Meta: meta("quality.low-test-ratio", audit.Low, "Few test files for the amount of code",
			"Add tests alongside the untested packages or modules; aim for at least one test file per ten source files."), Applies: anyPack},
			func(in *audit.Input) bool {
				src, tests := count(in)
				return src >= 10 && tests > 0 && float64(tests)/float64(src) < 0.1
			}),
		once(&audit.Check{Meta: meta("quality.no-ci", audit.Low, "No CI workflow runs the checks",
			"Add a CI workflow that runs lint, typecheck, tests, and a dependency audit on every pull request."), Applies: anyPack},
			func(in *audit.Input) bool {
				return !slices.ContainsFunc(in.Index.Files(), func(f scanFile) bool { return audit.MatchAny(ciFiles, f.Path) })
			}),
	}
}
