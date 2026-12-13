# SeniorKit — MVP Sprint Plan

> Status: **draft for review**. Nothing gets implemented until this plan is approved.
> Repo state at planning time: one commit. It holds only the `.claude/` dev tooling (agents, hooks, vendored skills). No application code exists yet.

## 1. MVP goal and success criteria

**Goal:** a developer or vibecoder can install SeniorKit (as a CLI or a Claude Code plugin) on a TypeScript (Next.js/React + Node) or Go project. With three commands they get:

- `init`: a lean, stack-specific AI config that is enforced by hooks.
- `update`: that config kept current as the project changes.
- `audit`: a trustworthy security and AI-setup score with concrete fixes.

The hosted dashboard is optional. Reports are uploaded only when the user opts in, and an upload contains audit metadata only.

All criteria below are checked automatically by `make verify-mvp` (S6-T8). The exceptions are criteria marked *(manual)*.

| # | Success criterion | Measured by |
|---|---|---|
| SC1 | Stack detection gets every facet right (language, framework, package manager, ORM/DB, auth, test runner, deploy target) on all 7 fixture projects. | Golden facet files |
| SC2 | After `init`, the clean fixtures (`next-app-clean`, `go-api-clean`) score **≥ 90** on `audit`. | verify-mvp |
| SC3 | `audit` detects **≥ 15 distinct issue types** across the vulnerable fixtures, with 100% recall on the planted issues listed in each `EXPECTED.yaml`. | Fixture benchmark test |
| SC4 | No finding of severity medium or above appears on the clean fixtures (false-positive budget = 0). | Fixture benchmark test |
| SC5 | Generated `CLAUDE.md` and `AGENTS.md` are **≤ 150 lines each**. Generated `.claude/` holds at most 7 agents and 24 skills, each ≤ 80 lines (amended 2026-11-12, ADR-0004; was 3 and 4). | Golden-file size assertions |
| SC6 | Running `init` twice in a row makes no change the second time (idempotent). | E2E test |
| SC7 | User-written content outside the SeniorKit-managed blocks stays byte-identical through every `init` and `update`. | Property test, 200 random docs |
| SC8 | Writing files without consent is impossible. A non-TTY run without `--yes` is always a dry run. | E2E test |
| SC9 | Generated hooks block, inside a real Claude Code session, both a commit that contains a planted secret and a commit whose tests fail. | *(manual)*, recorded demo |
| SC10 | No upload contains source code. The backend rejects any report payload with fields outside the allowlist. | Contract test, API test |
| SC11 | `init` runs in < 2 s and `audit` in < 3 s on a 5k-file repo (M-series Mac). The binary is static (`CGO_ENABLED=0`) and < 30 MB (25 MB until 0.2.1, which added the Postgres and MySQL drivers for per-task databases). | Benchmark in CI |
| SC12 | A fresh machine reaches the dashboard in ≤ 10 minutes: `brew install`, plugin install, `init`, `audit --upload`. | *(manual)* release checklist |
| SC13 | Coverage is ≥ 80% on the CLI core packages (detect, model, render, merge, audit) and ≥ 70% on backend services. | CI coverage gate |

## 2. Out of scope (MVP)

- Stacks other than TypeScript (Next.js / React-Vite / Node) and Go. This excludes Python, Rust, Java, mobile, and Vue/Svelte/Angular.
- A Cursor integration (`.cursor/rules`) and any other IDE plugin. Codex gets `AGENTS.md` only, with no Codex-specific plugin.
- LLM-powered analysis inside `audit`. All checks are deterministic: patterns, the Go AST, and manifest checks.
- Full TypeScript AST/type analysis (tree-sitter, tsc) and cross-file data-flow or taint analysis.
- Auto-fixing code. `audit` suggests fixes, and the plugin can ask Claude to apply them one at a time.
- SARIF output, a GitHub App or PR comments, and IDE diagnostics.
- Teams, organizations, sharing, roles, billing, and paid plans.
- Remote pack updates at runtime. In the MVP the CLI uses the packs embedded in its binary. The registry endpoint exists, but the CLI does not auto-download packs (see OQ6).
- Third-party or community packs and pack signing.
- Password reset by email, MFA, and SSO beyond GitHub OAuth (see OQ3).
- Telemetry or analytics of any kind.
- A public marketing site with SEO and server-side rendering. The landing page is an SPA route.
- Windows-specific hook scripts. Hooks call the cross-platform `seniorkit hook …`, but Windows gets only best-effort testing.

## 3. Architecture overview

SeniorKit is **CLI-first**. The Go binary is the product. Everything else is a thin layer around it.

- **CLI (`/cli`)**: scans the repo and builds a file index. It evaluates the declarative **detection rules** from the packs to get *facets* (framework, ORM, and so on). It selects **rules** from the single internal **rule model** and renders them to `CLAUDE.md`, `AGENTS.md`, and `.claude/` through templates. It then runs a **merge engine**: managed blocks plus a state file, so user content is preserved and every change is shown as a diff. It also runs the **audit engine**, which combines declarative pack checks with built-in Go AST checks, and a **hook runner** (`seniorkit hook <name>`) that the generated Claude Code hooks call.
- **Packs (`/packs`)**: one folder per stack, holding `pack.yaml` (detection rules, facets, rules, check definitions) and `templates/`. The folder is its own Go module that exposes an `embed.FS`, because `go:embed` cannot reach `../packs` from `/cli`. Adding a stack means adding a folder. The core does not change.
- **Plugin (`/plugin`)**: a Claude Code plugin with slash commands (`/seniorkit:init|update|audit|doctor`) and one skill. Commands call the CLI with `--json --dry-run`. Claude summarizes the diff, and the CLI applies it only after the user confirms.
- **Backend (`/backend`)**: a Go API. It handles accounts (email + GitHub OAuth), JWT access tokens with rotating refresh tokens, hashed CLI API keys, opt-in upload of audit-report metadata, per-project history, and a pack registry. Postgres sits behind sqlc and pgx, and the OpenAPI spec comes first.
- **Frontend (`/frontend`)**: React + Vite + TypeScript built with FSD. It provides the dashboard, report details, API keys, and the landing/quick-start pages, through a client generated from the OpenAPI spec.

```mermaid
flowchart LR
  subgraph local["Developer machine (code never leaves)"]
    user["User"]
    cc["Claude Code + SeniorKit plugin"]
    codex["OpenAI Codex"]
    cli["seniorkit CLI (Go static binary)"]
    packs[("Embedded packs: detect rules, rule model, templates, checks")]
    cfg["CLAUDE.md / AGENTS.md / .claude/ (agents, skills, hooks)"]
    user --> cc
    user --> cli
    cc -- "runs with --json, then --yes after confirm" --> cli
    cli -- "go:embed" --> packs
    cli -- "diff + preserve user content" --> cfg
    cfg -- "hooks call seniorkit hook ..." --> cli
    codex -- "reads" --> cfg
  end
  subgraph cloud["SeniorKit cloud"]
    api["Go API (handler / service / repository)"]
    db[("PostgreSQL")]
    fe["React FSD dashboard"]
    api --> db
    fe -- "JWT + refresh cookie" --> api
  end
  cli -- "opt-in upload: audit metadata only (API key)" --> api
  cli -. "pack versions (future auto-update)" .-> api
  browser["Browser"] --> fe
```

Contracts shared across components live in `/schemas` (JSON Schema). The backend and the frontend client are generated from `backend/api/openapi.yaml`.

- `audit-report.v1.json`: written by the CLI and validated by the backend.
- `cli-output.v1.json`: the CLI's `--json` output, which the plugin consumes.
- `pack.schema.json`: the pack definition format.

## 4. Repository structure

```text
seniorkit/
├── .claude/                      # SeniorKit's OWN dev tooling (exists today; dogfooded in S6)
├── .claude-plugin/
│   └── marketplace.json          # Claude Code marketplace manifest → points to /plugin
├── .github/
│   ├── workflows/{ci.yml,security.yml,release.yml}
│   └── dependabot.yml
├── go.work                       # modules: ./cli ./backend ./packs
├── .golangci.yml
├── .gitleaks.toml
├── .editorconfig  .gitignore  .env.example
├── Makefile                      # dev, lint, test, gen, verify-mvp, release-dry
├── docker-compose.yml
├── schemas/
│   ├── audit-report.v1.json
│   ├── cli-output.v1.json
│   └── README.md
├── testdata/fixtures/            # shared by CLI tests and verify-mvp
│   ├── next-app-clean/  next-app-vuln/  react-vite-node-clean/  node-api-vuln/
│   ├── go-api-clean/   go-api-vuln/    empty/
│   └── */EXPECTED.yaml           # expected facets + planted findings
│
├── cli/                          # module: github.com/<org>/seniorkit/cli
│   ├── cmd/seniorkit/main.go
│   ├── internal/
│   │   ├── command/              # cobra: root, init, update, audit, hook, login, doctor, version
│   │   ├── scan/                 # file index, .gitignore, manifest parsers (package.json, go.mod, lockfiles)
│   │   ├── detect/               # declarative detection engine → facets
│   │   ├── pack/                 # pack loader + schema validation (reads packs.FS)
│   │   ├── model/                # rule model, facet expression evaluator, selection
│   │   ├── render/               # CLAUDE.md / AGENTS.md / .claude renderers
│   │   ├── merge/                # managed-block parser, JSON settings merge, plan
│   │   ├── diff/                 # unified diff + TTY prompts
│   │   ├── fsx/                  # atomic writes, state file (.seniorkit/state.json)
│   │   ├── audit/
│   │   │   ├── engine/           # Check interface, runner, scoring, suppressions
│   │   │   ├── declarative/      # regex / absent_file / json_path / manifest_dep checks
│   │   │   ├── gocheck/          # go/ast checks (no cgo)
│   │   │   └── report/           # terminal + JSON reporters
│   │   ├── hook/                 # secret-scan, pre-commit, dep-audit runners
│   │   ├── secrets/              # secret rule set (shared by hook + audit)
│   │   ├── upload/               # opt-in report upload, payload preview
│   │   └── credentials/          # keychain / 0600 file storage
│   └── testdata/golden/
│
├── packs/                        # module: github.com/<org>/seniorkit/packs
│   ├── embed.go                  # //go:embed all:typescript all:go all:schema → var FS embed.FS
│   ├── schema/pack.schema.json
│   ├── typescript/
│   │   ├── pack.yaml             # detect, facets, rules, checks
│   │   └── templates/{claude-md,agents-md,agents,skills,hooks}/
│   └── go/
│       ├── pack.yaml
│       └── templates/...
│
├── plugin/
│   ├── .claude-plugin/plugin.json
│   ├── commands/{init.md,update.md,audit.md,doctor.md}
│   ├── skills/seniorkit-conventions/SKILL.md
│   └── TESTING.md                # manual test script
│
├── backend/                      # module: github.com/<org>/seniorkit/backend
│   ├── cmd/api/main.go
│   ├── api/openapi.yaml
│   ├── migrations/               # goose SQL migrations
│   ├── internal/
│   │   ├── config/               # env parsing + validation
│   │   ├── server/               # router, middleware (reqid, log, recover, cors, ratelimit, bodylimit, headers)
│   │   ├── apigen/               # oapi-codegen output (generated)
│   │   ├── auth/                 # jwt, password (argon2id), github oauth, refresh tokens
│   │   ├── handler/              # HTTP handlers (implement generated strict interface)
│   │   ├── service/              # user, apikey, project, report, pack
│   │   ├── repository/           # sqlc-generated + thin wrappers
│   │   │   └── queries/*.sql
│   │   └── platform/             # db pool, clock, id generation
│   └── test/integration/         # testcontainers suites
│
├── frontend/
│   ├── package.json  vite.config.ts  tsconfig.json  eslint.config.js  steiger.config.ts
│   └── src/
│       ├── app/                  # providers (QueryClient, Router), routes, global styles, error boundary
│       ├── pages/
│       │   ├── landing/  quick-start/  login/  auth-callback/
│       │   ├── dashboard/  report-detail/  api-keys/  not-found/
│       │   └── */index.ts
│       ├── widgets/
│       │   ├── app-header/  project-list/  report-summary/  issue-list/  api-key-table/
│       ├── features/
│       │   ├── login-by-email/  login-by-github/  logout/
│       │   ├── create-api-key/  revoke-api-key/  filter-issues/  copy-fix-prompt/
│       ├── entities/
│       │   ├── user/  project/  report/  issue/  api-key/
│       │   └── <slice>/{api,model,ui,index.ts}
│       └── shared/
│           ├── api/              # generated schema types, openapi-fetch client, auth/refresh
│           ├── config/           # Zod-validated env
│           ├── ui/               # Button, Input, Card, Table, Dialog, Toast
│           ├── lib/              # formatters, hooks
│           └── routes/           # route path constants
│
└── docs/
    ├── quick-start.md  commands.md  scoring.md  privacy.md
    ├── pack-authoring.md  checks.md (generated)
    ├── adr/                      # ADR-001 monorepo, ADR-002 pack format, ADR-003 merge strategy, ...
    └── security/threat-model.md
```

FSD rules are enforced by `eslint-plugin-boundaries` and `steiger`. A layer imports only from layers below it (`app → pages → widgets → features → entities → shared`). Slices on the same layer never import each other. All imports go through each slice's `index.ts`.

## 5. Sprint breakdown

Each sprint is 1 week. **Size:** S ≈ 2 h, M ≈ half a day, L ≈ 1 day. No task runs longer than a day. **Areas:** cli, plugin, packs, backend, frontend, infra.
Planned capacity assumes 1–2 developers working with AI assistants (see OQ1). If capacity is lower, items marked *(stretch)* move to the next sprint.

---

### Sprint 0 — Monorepo, CI, tooling, Docker Compose

**Goal:** a contributor can clone the repo, run `make dev`, and get the whole wired-up stack, with CI green and enforcing lint, tests, and security scans.

**User stories**
- As a developer contributing to SeniorKit, I want one command to boot the full local stack, so that I can start work in minutes.
- As a maintainer, I want CI to block insecure or unlinted code, so that a security tool is itself secure.

| ID | Area | Size | Deps | Task | Acceptance criteria |
|---|---|---|---|---|---|
| S0-T1 | infra | S | – | Repo skeleton: top-level dirs, README, `.editorconfig`, `.gitignore`, `.env.example`. Point `.claude/settings.json` at the in-repo hook (`$CLAUDE_PROJECT_DIR/.claude/hooks/go-format-on-edit.sh`) instead of the absolute path into another project. | Top-level tree matches §4. `git ls-files` contains no `.env`. The hook fires on a `.go` edit from a fresh clone. |
| S0-T2 | infra | M | T1 | `go.work` with the `cli`, `backend`, and `packs` modules, the Go toolchain pinned, and the cobra root plus `seniorkit version` with ldflags version and commit. | `go build ./...` passes in every module. `seniorkit version --json` prints version, commit, and date. |
| S0-T3 | packs | S | T2 | `packs/embed.go` exposes `FS embed.FS`, with stub `typescript/pack.yaml` and `go/pack.yaml`. | A CLI unit test lists both pack ids from the embedded FS. A `CGO_ENABLED=0` build succeeds. |
| S0-T4 | backend | M | T2 | Backend skeleton: `cmd/api`, env config with validation, a slog JSON logger, `/healthz` and `/readyz`, and graceful shutdown (SIGTERM, 10 s drain). | Missing required env makes startup fail with a clear message. A test sends SIGTERM during an in-flight request: the request completes and the process exits 0. |
| S0-T5 | frontend | M | T1 | Vite + React + TS (strict) with pnpm, FSD layer folders with `index.ts`, React Router, a QueryClient provider, and a Vitest + Testing Library smoke test. | `pnpm typecheck`, `pnpm test`, and `pnpm build` pass. |
| S0-T6 | frontend | S | T5 | ESLint flat config with `eslint-plugin-boundaries` for the FSD layers and public-API imports, plus `steiger`. | A planted `entities → features` import and a deep import that bypasses `index.ts` each fail `pnpm lint` (checked by a test fixture). |
| S0-T7 | infra | M | T4,T5 | `docker-compose.yml`: Postgres 16 with a healthcheck, a goose migrate job, the backend, and the frontend dev server. `make dev`. | On a clean machine, `make dev` gives `curl :8080/healthz` → 200 and the frontend on `:5173` within 90 s. |
| S0-T8 | infra | S | T2 | Root `.golangci.yml` (gosec, staticcheck, errcheck, revive, bodyclose, sqlclosecheck, noctx, contextcheck) and Makefile `lint`/`test`/`build` across all modules. | `make lint` exits non-zero on a planted violation in each module. |
| S0-T9 | infra | M | T6,T8 | GitHub Actions `ci.yml`: a Go job (lint, `test -race`, build) and a frontend job (lint, typecheck, test, build), with path filters and caching. | A PR with a failing test goes red. The full pipeline runs in < 8 min. |
| S0-T10 | infra | S | T9 | `security.yml`: gitleaks (full history), `govulncheck` per module, and `pnpm audit --audit-level=high`, on PRs and weekly. Plus `dependabot.yml`. | A branch with a planted fake AWS key fails CI. The scheduled run shows in the Actions history. |
| S0-T11 | infra | S | T1 | `docs/adr/` with ADR-001 (monorepo and Go modules, why packs is its own module) and ADR-002 (pack format draft). | Both ADRs merged, with the status "accepted" or "proposed". |

**Definition of Done:** CI is green on `main` and required for merging. `make dev` works on a clean machine. The README has a 5-step dev quick start. No secrets are in history (gitleaks passes).
**Demo:** fresh clone → `make dev` → healthz and the frontend shell. Open a PR that deliberately breaks an FSD import and contains a fake secret, and show both checks going red.

---

### Sprint 1 — CLI core: detection, rule model, rendering, diff/merge

**Goal:** `seniorkit init` detects the stack of every fixture and writes a lean `CLAUDE.md` and `AGENTS.md` through a diff the user reviews, preserving user content.

**User stories**
- As a vibecoder, I want `seniorkit init` to work out my stack without asking me questions, so that I get the right rules without knowing what to ask for.
- As a developer with an existing `CLAUDE.md`, I want to see a diff and keep my own rules, so that SeniorKit never destroys my work.
- As a pack author, I want to add a stack by writing YAML and templates, so that I never touch core code.

| ID | Area | Size | Deps | Task | Acceptance criteria |
|---|---|---|---|---|---|
| S1-T1 | infra | M | S0 | Fixture projects (minimal but realistic): `next-app-clean`, `react-vite-node-clean`, `go-api-clean`, `empty`, each with an `EXPECTED.yaml` of facets. Vuln fixtures come in S3. | Each fixture builds or typechecks. `EXPECTED.yaml` lists every facet. |
| S1-T2 | packs | M | S0-T3 | Pack schema v1 (`packs/schema/pack.schema.json`): `id`, `version`, `detect`, `facets`, `rules`, `templates`, `hooks`, `checks`. Go types plus a loader that validates and reports file and field. | Five invalid-pack fixtures each produce a specific error naming the file and field. Both real packs load. |
| S1-T3 | cli | M | S0-T2 | Scanner: walks the repo honoring `.gitignore`, skips `node_modules`, `vendor`, `.git`, and `dist`, and does not follow symlinks outside the root. Parses `package.json`, `go.mod`, and lockfiles into a `FileIndex`. | A 10k-file synthetic tree indexes in < 300 ms. Files > 1 MB are never read. A test proves a symlink escape is not followed. |
| S1-T4 | cli | L | T2,T3 | Declarative detection engine with the rule types `file_exists`, `glob`, `json_path`, `gomod_require`, and `content_regex` (bounded: ≤ 64 KB read, RE2 only). Produces facets with evidence. | Table tests cover each rule type. An unknown rule type is a load error. `init --json` prints facets plus the evidence paths. |
| S1-T5 | packs | M | T4,T1 | TypeScript pack detection: framework (next, react-vite, express, fastify), package manager from the lockfile (npm, pnpm, yarn, bun), ORM (prisma, drizzle, typeorm), auth (next-auth/auth.js, clerk, supabase, lucia), tests (vitest, jest, playwright), deploy (vercel, netlify, docker). | Detected facets equal `EXPECTED.yaml` for both TS fixtures (golden). |
| S1-T6 | packs | M | T4,T1 | Go pack detection: Go version, router (net/http, chi, gin, echo), DB (pgx, sqlc, gorm, database/sql), migrations (goose, golang-migrate, atlas), tests (std, testify), deploy (docker, fly, k8s). | Detected facets equal `EXPECTED.yaml` for `go-api-clean` (golden). |
| S1-T7 | cli | M | T2 | Rule model: `Rule{ID, Section, Level(must/should/never), Text, When, Targets(claude/agents/both), Rationale}`. A tiny facet-expression evaluator (`==`, `in`, `&&`, `\|\|`, `!`), with no general eval. Deterministic order. | Selection tests pass. Duplicate rule IDs across packs are a load error. Two runs give byte-identical output. |
| S1-T8 | packs | L | T7,T5,T6 | Rule content for both packs: ≤ 40 rules each across the sections Stack, Commands (filled from detected scripts, e.g. `pnpm test`), Security, Testing, Architecture, and Never. | Rendered `CLAUDE.md` is ≤ 120 lines for each clean fixture. Each rule is ≤ 2 lines. The rule checklist (concrete, testable, non-generic) is reviewed. |
| S1-T9 | cli | M | T7 | Renderers: one model renders to `CLAUDE.md` and `AGENTS.md` through `text/template`. Managed blocks are wrapped in `<!-- seniorkit:begin id=<id> hash=<sha> -->` … `<!-- seniorkit:end id=<id> -->`. | Golden-file tests cover 4 fixtures × 2 outputs. `go test ./... -update` regenerates the goldens. |
| S1-T10 | cli | L | T9 | Merge engine: parse the existing file into managed blocks and user text, then plan each block as `create`, `update`, `remove`, `unchanged`, or `conflict`. A managed block the user has edited (hash mismatch) is a conflict: the user's version is kept and the conflict is reported. A file without markers keeps its user text and gets managed blocks appended. | A property test over 200 random docs shows text outside markers is byte-identical. The conflict, create, update, and remove paths are each covered. |
| S1-T11 | cli | M | T10 | Diff and write: a colored unified diff (`NO_COLOR` respected), `--dry-run`, `--yes`, and a per-file confirmation on a TTY. A non-TTY run without `--yes` is a dry run and exits 3. Writes are atomic (temp file + rename). `.seniorkit/state.json` stores pack versions, facets, and block hashes. | A non-TTY run without `--yes` writes nothing (E2E). A second `init` reports "no changes". Interrupting mid-write leaves no partial file. |
| S1-T12 | cli | S | T11 | `init` command wiring, the `--json` output (`schemas/cli-output.v1.json`), and documented exit codes. | An E2E test runs the built binary on a copy of each fixture in a temp dir and asserts the files and the exit code. |

**Definition of Done:** golden tests pass for every fixture. SC1, SC6, SC7, and SC8 are green. Core packages have ≥ 80% coverage. ADR-003 (merge strategy and marker format) is accepted.
**Demo:** run `init` on `next-app-clean` and `go-api-clean`. Add a hand-written rule to `CLAUDE.md`, add a dependency, and run `init` again. The diff touches only the managed blocks, and the custom rule is untouched.

---

### Sprint 2 — Enforcement (agents, skills, hooks), `update`, Claude Code plugin

**Goal:** users install SeniorKit as a Claude Code plugin and get focused agents and skills, hooks that enforce the rules, and an `update` command that follows the project as it changes.

**User stories**
- As a vibecoder, I want Claude to be blocked from committing secrets or code with failing tests, so that safety doesn't depend on my memory.
- As a developer, I want to run `/seniorkit:init` inside Claude Code, so that I never leave my workflow.
- As a developer, I want `update` to refresh my config after I add Prisma, so that the rules keep up with the project.

| ID | Area | Size | Deps | Task | Acceptance criteria |
|---|---|---|---|---|---|
| S2-T1 | packs | M | S1 | `.claude/` templates per pack: at most 3 agents (e.g. `code-reviewer`, `test-writer`, `security-reviewer`) and at most 4 skills, each ≤ 80 lines and selected by facets. | Golden tests pass. Frontmatter validates against a pinned Claude Code agent/skill schema fixture. SC5 assertions pass. |
| S2-T2 | cli | M | S1 | The `internal/secrets` rule set covers AWS, GCP, GitHub, Stripe, Slack, OpenAI/Anthropic keys, private keys, JWT-like strings, and generic high-entropy assignments, with an allowlist file. | 15 of 15 planted secrets are detected in the test corpus, with 0 hits on the clean fixtures. Over 1 k files it runs in < 200 ms. |
| S2-T3 | cli | M | T2 | `seniorkit hook secret-scan` reads the Claude Code hook JSON from stdin, scans the content being written or committed, and exits 2 with the reason to block. | Unit tests run against recorded hook payloads for Write, Edit, and Bash `git commit`. Malformed stdin fails open with a warning on stderr (see OQ7). |
| S2-T4 | cli | M | T3 | `seniorkit hook pre-commit` runs the detected lint and test commands from `state.json` with a timeout. `seniorkit hook dep-audit` runs `pnpm/npm audit` or `govulncheck` if they are installed and otherwise degrades to a warning. | A failing test blocks with exit 2 and a summary. A missing tool gives a warning and never crashes. The timeout is honored. |
| S2-T5 | cli | M | T4 | JSON-aware merge of `.claude/settings.json`. It adds SeniorKit hook entries (identified by the `seniorkit hook` command prefix) and never removes or reorders user hooks or permissions. The diff is shown. | Tests with existing user hooks and permissions preserve them. Invalid JSON aborts with a message and writes nothing. |
| S2-T6 | cli | M | S1 | `update` command: re-scan, compare facets with `state.json`, print a "what changed" summary (e.g. `+orm: prisma → +3 rules`), then show the diff, including removed blocks. | A fixture-mutation test (adding prisma) matches the golden diff. With no changes it exits 0 and prints "up to date". |
| S2-T7 | cli | S | T4 | `--git-hooks` flag (opt-in) installs a `.git/hooks/pre-commit` that calls `seniorkit hook pre-commit`, so Codex users get enforcement too (see OQ8). | It never overwrites an existing git hook. It chains instead, or refuses with a message. Tested. |
| S2-T8 | plugin | M | S1-T12 | Plugin scaffold: `plugin/.claude-plugin/plugin.json`, the root `.claude-plugin/marketplace.json`, and `commands/{init,update,audit,doctor}.md`. | Plugin validation passes. A local `/plugin marketplace add ./` plus install exposes the 4 commands. |
| S2-T9 | plugin | M | T8 | Command flow: run the CLI with `--json --dry-run`, have Claude summarize the planned changes, ask the user, then run with `--yes`. If `seniorkit` is missing or too old, print the install command and stop. | `plugin/TESTING.md` script passes on both clean fixtures. No file changes before confirmation. The missing-binary path is tested. |
| S2-T10 | plugin | S | T8 | `seniorkit-conventions` skill: explains managed blocks so that Claude puts custom rules outside the markers. | In a manual session, a request to add a team rule lands outside the markers. A later `update` keeps it. |
| S2-T11 | cli | S | T8 | `seniorkit doctor`: binary version, plugin min-version compatibility, hooks registered and executable, optional tools present. `--json` output. | Exits 0 when healthy and 1 with actionable messages otherwise. The JSON validates against the schema. |

**Definition of Done:** the plugin installs from the local marketplace. SC5 and SC9 are verified and recorded. `update` golden tests pass. All hook runners fail safe and stay fast (< 1 s for secret-scan on a typical edit).
**Demo:** in Claude Code, run `/seniorkit:init` on `next-app-clean` → review the summary → accept. Ask Claude to commit a file with a fake Stripe key; the hook blocks it. Add prisma, run `/seniorkit:update`, and only the Prisma rules appear.

---

### Sprint 3 — Audit engine and first checks

**Goal:** `seniorkit audit` scores AI setup, security, and quality, and reports ≥ 15 issue types with fixes in both terminal and JSON form, with zero false positives on the clean fixtures.

**User stories**
- As a vibecoder, I want one score and a short list of what to fix first, so that I know whether my app is safe to ship.
- As a developer, I want JSON output with stable check IDs and a `--fail-under` gate, so that I can enforce it in CI.
- As a developer, I want to suppress a false positive with a written reason, so that the audit stays trustworthy.

| ID | Area | Size | Deps | Task | Acceptance criteria |
|---|---|---|---|---|---|
| S3-T1 | infra | L | S1-T1 | Vulnerable fixtures `next-app-vuln`, `node-api-vuln`, and `go-api-vuln`, with planted issues listed in `EXPECTED.yaml` (check ID, file, line). A benchmark test computes recall and precision for each check. | The benchmark test runs and prints a per-check table. CI fails on any missed planted issue or any medium-or-above finding on a clean fixture (SC3, SC4). |
| S3-T2 | cli | M | S1 | Engine: `Check` interface (ID, category, severity, `Run(ctx, *FileIndex) []Finding`), `Finding{CheckID, Severity, Confidence, File, Line, Message, Fix}`, a bounded parallel runner, and deterministic ordering. | Passes `-race`. Cancelling the context stops it within 100 ms. Output order is stable. |
| S3-T3 | cli | M | T2 | Declarative check types usable from `pack.yaml`: `regex` (include/exclude globs, RE2), `absent_file`, `json_path`, `manifest_dep`. | A test-only pack adds a new check with zero Go changes, and that check fires. |
| S3-T4 | cli | M | T2 | Scoring: category scores (`ai_setup`, `security`, `quality`) = 100 − Σ(severity weight × confidence), with a per-check cap. Overall = weighted average. Documented in `docs/scoring.md`. | Unit tests cover the boundary cases. Identical input gives an identical score. |
| S3-T5 | cli | M | T3,T4 | AI-setup checks: missing `CLAUDE.md` or `AGENTS.md`; bloated config (> 200 lines); no hooks; no secret-scan hook; no test command documented; stale config (`state.json` facets ≠ current). | Each check has a firing and a non-firing fixture test. |
| S3-T6 | cli | L | T3,S2-T2 | Cross-stack security checks: hardcoded secrets (reusing `internal/secrets`); `.env` tracked or not ignored; missing `.env.example`; missing lockfile; CORS `*` combined with credentials; hardcoded or weak JWT secret or `alg: none`. | Each fires on the vuln fixtures and is silent on the clean fixtures. |
| S3-T7 | packs | L | T3 | TypeScript checks: raw SQL with interpolation (`$queryRawUnsafe`, `sql.raw`, `knex.raw` + template literal); `dangerouslySetInnerHTML` without a sanitizer; `eval` or `new Function`; a route handler or server action that uses the request body without a zod/valibot parse (heuristic, confidence 0.6); cookies set without `httpOnly`/`secure`; no security headers in `next.config`. | Every check has a fixture case. No medium-or-above FP on the TS clean fixtures. |
| S3-T8 | cli | L | T2 | Go AST checks (`go/parser`, no cgo): SQL built with `fmt.Sprintf` or `+` and passed to `Query/Exec/QueryRow`; `InsecureSkipVerify: true`; `math/rand` used for token/secret/key identifiers; `exec.Command("sh","-c", nonConst)`; `http.Server` without timeouts or a bare `http.ListenAndServe`; ignored errors from `rows.Err`/`Close` on DB code (low). | Each check has a fixture. No FP on `go-api-clean`. |
| S3-T9 | cli | M | T2 | Quality checks: no test files; test-to-source ratio < 0.1; no test script or CI workflow; no linter config. | Each check has a firing and a non-firing fixture. |
| S3-T10 | cli | M | T2 | Suppressions: `.seniorkit/audit-ignore.yaml` (check ID + path glob + required `reason` + optional `expires`) and inline `seniorkit-ignore <CHECK-ID>: <reason>`. | A suppression without a reason is rejected. An expired one is reported as a finding. Suppressed findings are counted in the JSON. |
| S3-T11 | cli | M | T4 | Reporters: terminal output (score per category, "fix these first" top 5, findings grouped by severity, plain when not a TTY) and JSON (`schemas/audit-report.v1.json`: `schemaVersion`, `toolVersion`, packs, facets, findings with path and line, **no code snippets**). `--fail-under N`. | The JSON validates against the schema in tests. Golden terminal output. `--fail-under` exit codes are tested. |
| S3-T12 | plugin | S | T11 | `/seniorkit:audit`: run `--format json`, summarize, and offer to fix the top issues one at a time, asking before each edit. | `TESTING.md` scenario on `go-api-vuln`: the score goes up after the accepted fixes. |

**Definition of Done:** SC2, SC3, SC4, and SC11 (audit part) are green. `audit-report.v1` is frozen. `docs/checks.md` is generated from the check registry. Every check has an ID, severity, fix text, and fixture coverage.
**Demo:** audit `go-api-vuln` (score around 40) → read the top fixes → let Claude apply 3 fixes via `/seniorkit:audit` → re-audit and watch the score rise. Then show `--fail-under 80` failing a CI job.

---

### Sprint 4 — Backend API

**Goal:** users can sign up, manage CLI API keys, and upload and browse audit-report metadata through a documented, integration-tested API.

**User stories**
- As a developer, I want to sign in with GitHub, so that I don't have to manage another password.
- As a developer, I want to create and revoke CLI API keys, so that I control what can upload to my account.
- As a developer, I want an audit history per project, so that I can see whether security is improving.
- As a vibecoder, I want to see exactly what will be uploaded before it happens, so that I can trust my code stays on my machine.

| ID | Area | Size | Deps | Task | Acceptance criteria |
|---|---|---|---|---|---|
| S4-T1 | backend | M | S0-T4 | OpenAPI 3.1 spec (`backend/api/openapi.yaml`) for every endpoint below, with RFC 9457 problem+json errors and cursor pagination. oapi-codegen strict-server generation. Spec linted (redocly) in CI. | `make gen` is reproducible (CI checks for no diff). The lint passes. |
| S4-T2 | backend | M | T1 | goose migrations for `users`, `oauth_identities`, `refresh_tokens`, `api_keys`, `projects`, `reports`, `pack_versions`. sqlc queries, every one parameterized. | Up and down migrations are tested with testcontainers. `sqlc vet` passes. No string-built SQL (golangci rule). |
| S4-T3 | backend | M | S0-T4 | Middleware: request ID, slog access log (redacts `Authorization`, cookies, and tokens), panic recovery, CORS allowlist from env, 1 MB body limit, security headers, and rate limiting (per-IP and per-API-key token buckets returning 429 with `Retry-After`). | Each middleware has a unit test. A log-capture test proves tokens never appear in logs. |
| S4-T4 | backend | L | T2,T3 | Email and password auth: register and login (argon2id), JWT access tokens (15 min), opaque refresh tokens stored hashed, rotated on use, sent in an `HttpOnly; Secure; SameSite=Strict` cookie, with reuse detection that revokes the token family. Logout. | Integration tests cover rotation and reuse revocation. An unknown user gets the same response and similar timing as a wrong password. Error messages are generic. |
| S4-T5 | backend | M | T4 | GitHub OAuth: state + PKCE, a callback that links or creates the user, then a redirect to the frontend. | A test against an `httptest` fake GitHub server passes. A state mismatch returns 400. An email collision is handled according to OQ3. |
| S4-T6 | backend | M | T4 | API keys: create (returns `sk_live_<base62 32B>` once; stores the SHA-256 and a display prefix), list (name, prefix, created and last-used times), revoke. API-key auth middleware for the CLI routes. | The plaintext key is never stored or logged (test). A revoked key returns 401. Constant-time comparison. |
| S4-T7 | backend | L | T6,S3-T11 | Reports: `POST /v1/reports` (API key) validates against `audit-report.v1` with **unknown fields rejected**, caps findings at ≤ 2000, and upserts the project by its client-generated project UUID. `GET /v1/projects`, `GET /v1/projects/{id}/reports`, `GET /v1/reports/{id}` (JWT). | An IDOR test on every route: user A gets 404 on user B's resources. A payload with a `snippet` or `source` field returns 422 (SC10). |
| S4-T8 | backend | M | T2 | Pack registry: `GET /v1/packs`, `GET /v1/packs/{id}/versions`, and `GET /v1/packs/{id}/versions/{v}/download` (tarball + `Digest: sha-256`), seeded from the embedded packs at deploy time. | The checksum matches the body. Path-traversal or malformed id/version returns 400. |
| S4-T9 | cli | M | T6,T7 | `seniorkit login` (paste an API key; stored in the OS keychain via go-keyring, with a 0600-file fallback) and `audit --upload`. It prints the exact fields being sent plus "No source code is uploaded", then requires confirmation or `--yes`. `--print-payload` shows the JSON without sending it. Upload is never the default. | E2E test against the compose backend. The payload is checked against the schema allowlist on the CLI side as well. |
| S4-T10 | backend | M | T4–T8 | testcontainers integration suites for each feature (handler → service → repo). `/readyz` checks the DB. A CI job runs `go test -tags=integration`. | All suites pass in CI. Service-layer coverage ≥ 70%. |
| S4-T11 | backend | S | T10 | `docs/security/threat-model.md` (STRIDE for auth, uploads, and API keys) and `docs/privacy.md` (exactly what is uploaded). | Reviewed. Every threat maps to a mitigation or an accepted risk. |

**Definition of Done:** every endpoint is in the OpenAPI spec and integration-tested. IDOR tests pass. govulncheck and gosec are clean. SC10 is green. Docker Compose runs the backend with migrations.
**Demo:** register → create an API key via HTTPie → `seniorkit login` → `seniorkit audit --upload` on `go-api-vuln` (showing the payload preview) → list the project history via the API.

---

### Sprint 5 — Frontend dashboard

**Goal:** users can log in, manage API keys, and browse projects and audit reports in an FSD-compliant React app.

**User stories**
- As a vibecoder, I want a quick-start page with the exact commands to run, so that I am set up in 5 minutes.
- As a developer, I want to see my projects with their latest score and trend, so that I know where to focus.
- As a developer, I want every issue shown with its fix and a ready-to-paste prompt, so that I can act on it myself or hand it to Claude.

| ID | Area | Size | Deps | Task | Acceptance criteria |
|---|---|---|---|---|---|
| S5-T1 | frontend | M | S4-T1 | `shared/api`: types generated by `openapi-typescript` and an `openapi-fetch` client. The access token is kept in memory only. On a 401 the client refreshes once (single-flight) and retries. `shared/config`: Zod-validated env. | `pnpm gen:api` is deterministic (CI diff check). A test shows that 5 concurrent 401s trigger exactly one refresh. |
| S5-T2 | frontend | M | T1 | `shared/ui`: accessible Button, Input, Card, Table, Dialog, and Toast, with design tokens (see OQ10 for the UI library). | Every component passes axe in Vitest. Keyboard navigation is tested for Dialog. |
| S5-T3 | frontend | M | T1 | Entities `user`, `project`, `report`, `issue`, `api-key`: Zod parsers at the API boundary, query-key factories, query hooks, and small UI pieces (`ScoreBadge`, `SeverityTag`). | Unit tests. Each slice is imported only through its `index.ts` (lint). |
| S5-T4 | frontend | M | T2,T3 | `pages/login` and the features `login-by-email`, `login-by-github`, and `logout`. A route guard in `app/`. `pages/auth-callback`. | Zod form validation with error messages. The user is redirected back to the original route after login. Logout clears the query cache. |
| S5-T5 | frontend | M | T2 | `pages/landing` and `pages/quick-start`, with content imported from `/docs/quick-start.md` at build time and copy-to-clipboard command blocks. | Lighthouse accessibility ≥ 95. The rendered markdown is sanitized (no raw HTML). |
| S5-T6 | frontend | M | T3,T4 | `pages/dashboard` and `widgets/project-list`: the latest score per project, the trend over the last 5 reports, and an empty state with CLI instructions. | Tests cover the loading, empty, error, and data states. |
| S5-T7 | frontend | L | T3 | `pages/report-detail`, `widgets/report-summary`, `widgets/issue-list`, `features/filter-issues`, and `features/copy-fix-prompt`: scores per category, issues grouped by severity, and fix text. | Renders 2000 findings smoothly (virtualized or paginated). An injection test shows `<img onerror>` in a message renders as text. Filters are kept in the URL. |
| S5-T8 | frontend | M | T3,T2 | `pages/api-keys`, `widgets/api-key-table`, and the features `create-api-key` and `revoke-api-key`. A newly created key is shown once with a copy button and a warning. Revoking asks for confirmation in a dialog. | The plaintext key is not kept in the query cache or in storage after the dialog closes (test). |
| S5-T9 | frontend | S | T4 | `app/`: an error boundary, a 404 page, and lazy-loaded routes. | The error-boundary test passes. The main bundle is < 200 KB gzipped. |
| S5-T10 | frontend | S | T7 | Security pass: CSP and security headers for the served SPA (served by the backend or by the host config; see OQ5), with no tokens in `localStorage` or `sessionStorage`. | A header test passes. A lint rule bans `localStorage` in `shared/api`. |
| S5-T11 | frontend | M | T4–T8 | One Playwright smoke test against Docker Compose: login → create a key → seed an uploaded report → open the report detail. *(stretch)* | Green in CI as a separate job. |

**Definition of Done:** every MVP page is implemented with tests. FSD lint (boundaries + steiger) is clean. axe passes. No tokens are in browser storage. The frontend is generated from the current OpenAPI spec.
**Demo:** log in with GitHub → create an API key → run `seniorkit login` and `audit --upload` from a terminal → the project appears on the dashboard → open the report detail → copy the fix prompt into Claude Code.

---

### Sprint 6 — Hardening, docs, release packaging

**Goal:** ship v0.1.0, installable through Homebrew, `go install`, and the Claude Code plugin marketplace, with docs and with every success criterion verified.

**User stories**
- As a new user, I want `brew install seniorkit` plus one plugin command, so that setup is trivial.
- As a security-conscious user, I want signed, reproducible releases with an SBOM, so that I can trust the binary I run on my code.
- As a pack author, I want a pack-authoring guide, so that I can propose a new stack.

| ID | Area | Size | Deps | Task | Acceptance criteria |
|---|---|---|---|---|---|
| S6-T1 | infra | M | – | goreleaser: darwin, linux, and windows × amd64 and arm64, `CGO_ENABLED=0`, checksums, an SBOM (syft), cosign keyless signing, and a Homebrew tap formula. `release.yml` runs on tag. | A test tag produces a release. `brew install <org>/tap/seniorkit` works on macOS arm64. `cosign verify-blob` passes. |
| S6-T2 | infra | S | T1 | `go install github.com/<org>/seniorkit/cli/cmd/seniorkit@vX` works (module path and embedded packs resolve). | Verified in a clean `golang` container. |
| S6-T3 | plugin | S | T1 | Marketplace release: versioned `marketplace.json`, a plugin `minCliVersion` check, and install docs. | On a fresh Claude Code, `/plugin marketplace add <org>/seniorkit` plus install makes all commands work. |
| S6-T4 | docs | M | – | `/docs`: quick start, a command reference generated from cobra, a pack-authoring guide, a check catalog generated from the packs, scoring, and privacy. | The generated docs are diff-checked in CI. The quick start is followed verbatim on a fresh machine (SC12). |
| S6-T5 | cli | M | – | Go fuzz tests for the managed-block parser, pack loader, facet-expression parser, and hook stdin parser. Fuzzing of the report validation on the backend. | Each target fuzzes for 10 minutes with no crash. The seed corpus is committed. |
| S6-T6 | backend | M | – | Backend hardening: an http.Server timeout audit, DB pool limits, query timeouts via context, migrations at deploy, and a run of the `security-review` + `golang-security` skills. Fix the findings. | No high or critical gosec/govulncheck findings. The findings and resolutions are written up in an ADR. |
| S6-T7 | frontend | S | – | `frontend-security` skill audit and fixes. | No high findings remain. The report is stored in `docs/security/`. |
| S6-T8 | infra | M | – | `make verify-mvp`: runs `init` and `audit` on every fixture and asserts SC1–SC8 and SC11. A CI job runs it. | Green in CI. A failing threshold produces a readable report. |
| S6-T9 | infra | M | – | Deploy the backend and frontend to the chosen host (OQ5): production env from secrets, migrations, healthchecks, TLS. | A staging URL passes the Playwright smoke test. No secrets are in the repo (gitleaks). |
| S6-T10 | cli | S | T8 | Dogfooding: run `seniorkit init` on the SeniorKit repo itself and reconcile the result with the existing `.claude/` tooling. | `seniorkit audit` scores ≥ 90 on this repo. Existing custom agents are preserved. |
| S6-T11 | infra | S | all | Release checklist, `CHANGELOG.md`, and the v0.1.0 tag. | Tag released. The checklist is completed and signed off. |

**Definition of Done:** `make verify-mvp` is green. SC12 has been run manually on a fresh machine. The release artifacts are signed and published. The plugin is installable from the marketplace. The docs are published.
**Demo:** on a fresh machine: `brew install` → install the plugin in Claude Code → `/seniorkit:init` → `/seniorkit:audit` → `seniorkit audit --upload` → the report shows up in the hosted dashboard.

---

### Sprint 7 — SeniorKit in CI (v0.2)

> Added 2026-10-31, after S0–S6. Approved 2026-10-31 with the defaults for OQ15–OQ17: the Action in its own repository, SARIF upload as an input that can be turned off, and failing on new `medium`+ findings. v0.1.0 is not released yet (OQ18), so T4, T6, and T7 wait for it; T9 waits for OQ5.
>
> **Status:** T1, T2, T3, T5, T8, T10, and T11 are done. T4, T6, and T7 are blocked on the release, T9 on OQ5. The manual checks still open are T8's "Cursor reads AGENTS.md" (record the Cursor version) and SC14's code-scanning check.

**Goal:** a team adds one step to its GitHub workflow and gets SeniorKit findings in code scanning and the job summary. On an existing codebase it gates only *new* findings, so adoption doesn't start with fixing every old issue.

**Why this sprint:** `audit --fail-under` already works in CI, but a single score is a blunt gate. Adoption needs three things: findings shown where reviewers look (SARIF), a way to adopt on a repository that already has findings (a baseline), and a one-line setup (a GitHub Action). All three reuse the audit engine, and none needs the hosted backend.

**Precondition:** v0.1.0 is released (S6-T11) before T4 starts, because the Action installs a signed release. T1–T3, T7, and T8 do not depend on it.

**New success criteria** (checked by `make verify-mvp` unless marked *manual*)

| # | Success criterion |
|---|---|
| SC14 | `audit --format sarif` validates against the SARIF 2.1.0 schema on every fixture. GitHub code scanning accepts it and shows the alerts on the right lines (*manual*, once). |
| SC15 | With a baseline written from a fixture, re-auditing unchanged code exits 0. Adding one planted issue exits 4. Inserting lines above an existing finding creates no new finding. |
| SC16 | The Action verifies the binary's cosign signature before running it. It finishes in under 60 s on a fixture, not counting runner setup. |

**User stories**
- As a reviewer, I want SeniorKit findings as code-scanning alerts on the changed lines, so I see them in the pull request.
- As a team lead with a large existing codebase, I want CI to fail only on findings the pull request introduces, so we can adopt SeniorKit today and pay down the rest later.
- As a maintainer, I want one `uses:` line in my workflow, so setup takes a minute and the binary is verified.

| ID | Area | Size | Deps | Task | Acceptance criteria |
|---|---|---|---|---|---|
| S7-T1 | cli | M | – | `audit --format sarif` (SARIF 2.1.0). One `rule` per check: id, title, fix as help, severity mapped to `level` plus a `security-severity` score for security checks. A `result` per finding with file and line, and **no code snippets**. Suppressed findings are emitted with `suppressions` (kind `external`, justification = the reason). Findings without a file are anchored to a fixed file per check (e.g. `CLAUDE.md`). | Validates against the official SARIF 2.1.0 schema in tests, on every fixture. A golden test covers `go-api-vuln`. No `snippet` or `contextRegion` anywhere (test). |
| S7-T2 | cli | M | T1 | Stable finding fingerprints: check id + file + a hash of the trimmed line text, so a finding keeps its identity when lines move. The fingerprint goes into the JSON report (`fingerprint`, optional, so `audit-report.v1` stays compatible) and SARIF `partialFingerprints`. | Inserting lines above a finding keeps its fingerprint. Editing the flagged line changes it. The backend accepts reports with the new optional field (contract test). |
| S7-T3 | cli | M | T2 | Baselines: `audit --write-baseline FILE` records the current fingerprints. `audit --baseline FILE --fail-on-new SEVERITY` exits 4 when a finding at or above that severity is not in the baseline. Text and SARIF output mark baseline findings as existing. The file holds fingerprints and check ids only, never code. | SC15 tests. A baseline file with unknown fields or a different schema version is rejected with a clear message. Documented in `docs/ci.md`. |
| S7-T4 | infra | M | S6-T11, T1 | GitHub Action (composite, in its own repository; see OQ15). It installs a pinned SeniorKit version from the release and verifies `checksums.txt` with cosign and then the archive checksum. It runs `audit` with the inputs `path`, `fail-under`, `baseline`, `fail-on-new`, and `sarif`, and uploads the SARIF with `github/codeql-action/upload-sarif` (pinned by SHA). Third-party actions are pinned by SHA. | A tampered archive or signature fails the step before the binary runs (test). The inputs are documented in its README. |
| S7-T5 | cli | S | – | `audit --format markdown`: score per category, the top 5 fixes, and counts by severity, sized for `$GITHUB_STEP_SUMMARY` or a PR comment. No snippets. The Action writes it to the job summary. | Golden test. Stays under GitHub's 1 MiB summary limit with 2000 findings (only the counts and top fixes are listed). |
| S7-T6 | infra | S | T4 | Action test workflow: a matrix over the clean and vulnerable fixtures that asserts exit codes, a valid SARIF file, and the job summary. | Green on the Action repository. The vulnerable fixture fails and the clean one passes. |
| S7-T7 | infra | S | T4 | Dogfood: this repository's CI runs the Action with a committed baseline and uploads SARIF to code scanning (needs the repository public, or GitHub Advanced Security; see OQ16). | A planted issue on a test branch shows as an alert on the PR and fails the job. Suppressions in `.seniorkit/audit-ignore.yaml` still apply. |
| S7-T8 | cli | S | – | Cursor: confirm that current Cursor reads `AGENTS.md` (manual, with the version recorded) and document it. Add the check `ai.legacy-cursorrules` (low): a `.cursorrules` file is deprecated, so move its rules to `AGENTS.md` or `.cursor/rules/`. A spike notes whether Cursor's hooks could run `seniorkit hook` (the decision goes to v0.3). | The check has a firing and a non-firing fixture test. The docs state what Cursor gets today. |
| S7-T9 | infra | M | OQ5 | Carried over from S6-T9: deploy the backend and frontend to the chosen host. *(stretch: only if OQ5 is decided before the sprint starts)* | As S6-T9. |
| S7-T10 | infra | S | T1–T3 | Extend `make verify-mvp` with SC14 (schema validation per fixture) and SC15 (baseline round trip and line-shift stability). | Green in CI. Breaking either criterion produces a readable FAIL line. |
| S7-T11 | docs | S | all | `docs/ci.md` (the Action, baselines, SARIF, and gating strategies), the regenerated `docs/commands.md`, ADR-0010 (SARIF mapping, fingerprint design, anchors for findings without a file), and a `CHANGELOG.md` section for v0.2.0. | The generated docs diff check passes. The ADR is accepted. |

**Definition of Done:** SC14–SC16 are green, with SC14's code-scanning part checked once by hand. The Action is tagged `v1` and used by this repository's CI. `docs/ci.md` is published. No new medium-or-above finding appears on the clean fixtures (SC4 still holds).
**Demo:** add the Action to a fork of a fixture repository → open a PR that adds a `fmt.Sprintf` SQL query → the alert appears on that line in the PR and the job fails → the same PR without the new query passes, although the old findings are still in the baseline.

**Sprint 7 risks**

| Risk | Likelihood / impact | Mitigation |
|---|---|---|
| v0.1.0 isn't released when T4 starts | Medium / High | T1–T3, T5, T8, and T10 come first and need no release. T4–T7 move to the next sprint if the release slips. |
| Code scanning isn't available on a private repository without GitHub Advanced Security | High / Medium | The job summary (T5) and exit codes work everywhere. SARIF upload is an input that can be turned off. |
| Fingerprints change when the flagged line is reformatted, so old findings show up as new | Medium / Medium | Hash the line text with whitespace normalized. Document `--write-baseline` as the reset. SC15 covers line moves. |
| SARIF findings without a file location are dropped or misplaced by GitHub | Medium / Low | Anchor them to a fixed file per check (T1), validated against code scanning once by hand (SC14). |

**Left for later (v0.3 backlog):** a Python pack; remote pack updates with pack signing (OQ6); type-aware TypeScript checks; per-package rules in monorepos (ADR-0009); Cursor hooks (after the T8 spike); the GitLab and other CI integrations.

**Open questions for Sprint 7**

15. **Where the Action lives.** In its own repository (`burhon97/seniorkit-action`, the plan's choice: it can be versioned and listed on the Marketplace on its own) or as `action.yml` in this repository?
16. **Repository visibility for dogfooding.** SARIF upload to code scanning needs the repository public or GitHub Advanced Security. Is this repository public by T7, or does T7 stop at the job summary?
17. **Gating default.** Should the Action fail on new findings of `medium` and above by default (the plan's choice), or report only until a team opts in?
18. **Release timing.** Is v0.1.0 released at the start of Sprint 7 (the plan assumes so), or should T4–T7 wait for the next sprint?

### Sprint 8 — Python pack (v0.3)

> Added and approved 2026-10-31 with the defaults for OQ19–OQ21. Needs no release, public repository, or host.
>
> **Status:** T1–T11 are done. `make verify-mvp` passes SC17 with 4 Python fixtures and 16 Python issue types. Still manual: run the generated hooks in a real Claude Code session on a Python project (as SC9 for TypeScript and Go).

**Goal:** `init`, `update`, `audit`, and the hooks work on a Python project (Django, FastAPI, or Flask, managed with uv, Poetry, or pip) as well as they do on TypeScript and Go.

**Why this sprint:** Python is the largest stack SeniorKit does not cover, and adding it tests the claim that a new stack is a pack, not a core change. The only core changes allowed are parsers and generic extension points that any later pack can reuse.

**New success criteria**

| # | Success criterion |
|---|---|
| SC17 | The Python fixtures meet SC1–SC4 and SC14: exact facets, clean fixtures ≥ 90 after `init`, 100% recall on planted issues, no medium-or-above false positive, valid SARIF. The vulnerable fixtures exercise ≥ 12 Python issue types. |

**User stories**
- As a FastAPI or Django developer, I want `seniorkit init` to know my framework, package manager, and test runner, so the rules and commands fit my project.
- As a vibecoder writing Python with an AI assistant, I want the audit to catch SQL built with f-strings, `shell=True`, unsafe deserialization, and debug mode in production.

| ID | Area | Size | Deps | Task | Acceptance criteria |
|---|---|---|---|---|---|
| S8-T1 | cli | M | – | Python manifests in the scanner: `pyproject.toml` (PEP 621 dependencies and optional dependencies, PEP 735 dependency groups, Poetry and uv sections, `requires-python`) and `requirements*.txt`. Names are normalized (PEP 503). A malformed file is an error naming the file. | Table tests per format. Comments, extras, markers, `-r` includes, and URLs don't break parsing. |
| S8-T2 | cli | M | T1 | Generic extension points: the condition `py_require`, `manifest_dep.python`, `pyproject.toml` as a workspace manifest, and uv workspace `members`. | Unit tests. The pack schema documents both. No Python-specific code outside scan and these two switches. |
| S8-T3 | infra | L | – | Fixtures `fastapi-clean`, `django-clean`, `flask-vuln`, and `django-vuln`, with `EXPECTED.yaml`. | The benchmark and verify-mvp pick them up with no list to edit. |
| S8-T4 | packs | M | T2 | Python pack detection: framework, package manager (uv, Poetry, PDM, Pipenv, pip), ORM (SQLAlchemy, SQLModel, Django ORM), migrations (Alembic, Django), database, auth (JWT), validation (Pydantic), test (pytest), lint (Ruff, mypy), deploy (Docker, Fly). | Facets equal `EXPECTED.yaml` on every Python fixture (SC1). |
| S8-T5 | packs | L | T4 | Python rules (≤ 40) and two skills (API endpoint, DB migration). Commands use the package manager (`uv run pytest`, `poetry run pytest`, `python -m pytest`). | Generated `CLAUDE.md` ≤ 120 lines on the clean fixtures (SC5). Golden files. |
| S8-T6 | cli | M | T5 | Hooks: pre-commit runs Ruff, mypy (when configured), and pytest. Dependency audits run `pip-audit` when a manifest or lockfile changes, with a warning when it is missing. | Hook tests for the commands and the `pip-audit` output format. |
| S8-T7 | packs | L | T2 | About 15 Python security checks: SQL built with f-strings, `%`, or `+` passed to `execute`, `raw`, or `text`; `shell=True` and `os.system`; `pickle`/`marshal` loads; `yaml.load` without a safe loader; `eval`/`exec`; `verify=False`; Django `DEBUG = True`, `ALLOWED_HOSTS = ['*']`, a hardcoded `SECRET_KEY`; Flask `debug=True`; JWT decode without signature checks; MD5 or SHA-1 for passwords; `random` for tokens; `mark_safe` on input; `tempfile.mktemp`. | Each check fires on a vulnerable fixture and not on the clean ones (SC3, SC4). |
| S8-T8 | cli | S | T1 | Core checks learn Python: source and test files (`test_*.py`, `conftest.py`), env reads (`os.environ`, `os.getenv`), Python lockfiles (`uv.lock`, `poetry.lock`, `pdm.lock`, `Pipfile.lock`, fully pinned requirements), CORS and JWT patterns. | Firing and non-firing tests per check. |
| S8-T9 | cli | S | – | `ignore_comments` for regex checks: matches on comment-only lines (`#`, `//`, `/*`, `*`) are skipped. The Python checks use it. | A commented-out `eval(` is not reported (test). |
| S8-T10 | infra | S | T3–T8 | SC17 in `make verify-mvp`. | Green in CI. |
| S8-T11 | docs | S | all | Pack-authoring docs for `py_require` and `ignore_comments`, the quick start for Python, the checks catalog, ADR-0011, and the CHANGELOG. | The generated docs diff check passes. |

**Definition of Done:** SC1–SC8, SC11, SC14, SC15, and SC17 are green. `docs/checks.md` lists the Python checks. The core gained no Python branches outside the scanner and the two generic switches.
**Demo:** run `init` on `fastapi-clean` and show the uv commands in `CLAUDE.md` → run `audit` on `flask-vuln` and fix the f-string SQL → re-audit and watch the score rise.

**Out of scope:** Jupyter notebooks, conda, type-aware or AST analysis of Python (the checks are patterns, with confidence below 1 where heuristic), and Python versions below 3.10.

**Open questions for Sprint 8** (answered with the defaults)

19. **Frameworks:** Django, FastAPI, and Flask. Yes.
20. **Package managers:** uv, Poetry, and pip get commands; PDM and Pipenv are detected and get the commands through `pdm run` or `pipenv run`.
21. **Minimum Python:** 3.10.

## 6. Risks and mitigations

| Risk | Likelihood / impact | Mitigation |
|---|---|---|
| **Competition from the built-in `/init`** (Claude Code's `/init`, Codex's equivalent) and from Anthropic or OpenAI shipping better defaults. | High / High | Compete where a generic `/init` cannot follow: (1) **enforcement**, meaning hooks that block secrets and failing tests; (2) **stack depth**, meaning rules keyed to the detected ORM, auth, and deploy target; (3) **`audit`**, a measurable score; (4) **`update`**, which keeps config in sync over time. Support importing an existing `/init`-generated `CLAUDE.md` as user content, so users can run both. Re-benchmark against the built-in `/init` output every release. |
| **Generated config bloat** that degrades model performance, the very failure SeniorKit exists to fix. | Medium / High | Hard budgets enforced by tests (SC5): ≤ 150 lines per file, ≤ 40 rules per pack, ≤ 2 lines per rule, ≤ 3 agents and ≤ 4 skills. Rules are selected by facets, never by "include everything". An audit check flags bloat in our own output too. Every rule must be concrete and testable (a review checklist in pack-authoring.md). |
| **False positives in audits** that destroy trust and get the tool uninstalled. | High / High | Zero-FP budget on the clean fixtures as a CI gate (SC4). Each finding carries a confidence value, and heuristic checks are capped at low or medium severity. Suppressions require a reason. Check IDs are stable. A "report false positive" link goes in the output. New checks ship to an `experimental` tier first, which is excluded from the score. |
| **Changes to the Claude Code plugin or hooks format.** | Medium / Medium | Keep the plugin thin: all logic lives in the versioned CLI, and the plugin is markdown that calls `seniorkit … --json`. Pin a schema fixture for the plugin, hook, and agent formats and test against it. `doctor` detects incompatibilities. Track the Claude Code changelog each sprint. The CLI's own output works without the plugin. |
| **Codex lacks equivalent hooks**, so enforcement is weaker for Codex users. | High / Medium | The opt-in `--git-hooks` installs git pre-commit enforcement that works with any agent (S2-T7). Document the parity gap clearly. |
| **Stack detection errors** in monorepos, workspaces, or unusual layouts. | Medium / Medium | Detection reports its evidence. `--json` shows why each facet was chosen. A `seniorkit.yaml` override file (facets only) is a small extension point. The MVP scans only the repo root plus one workspace level (see OQ9). |
| **Regex-based TypeScript checks are imprecise** without an AST. | High / Medium | Restrict TS checks to high-signal patterns. Mark heuristic checks with a lower confidence. Leave the detection engine open to a pure-Go TS parser later. |
| **Privacy and trust in uploads**, e.g. paths revealing internal names. | Low / High | Opt-in only, a payload preview, a schema allowlist on both the client and the server, no snippets, and a documented privacy page. Optional `--redact-paths` (see OQ4). |
| **External tools missing** (govulncheck, npm audit, gitleaks) on user machines. | High / Low | The built-in secret scanner has no external dependency. Dependency audits degrade to a warning, and `doctor` reports what's missing. |
| **Schedule risk**: 7 one-week sprints with ≤ 1-day tasks is tight. | Medium / Medium | The CLI comes first, so a usable product exists after S3 even if the backend and frontend slip. *(stretch)* items are pre-marked. The web dashboard can move to v0.2 without blocking the CLI release. |
| **Supply chain for SeniorKit itself**: a compromised release would reach users' repos. | Low / High | cosign signing, an SBOM, pinned GitHub Actions by SHA, Dependabot, gitleaks, and minimal dependencies in the CLI. |

## 7. Open questions (decisions needed before Sprint 1)

1. **Sprint count and capacity.** The brief asks for about 5–6 sprints but lists 7 phases (Sprint 0 + 6). This plan uses **7 one-week sprints (S0–S6)**. Is that acceptable, or should the plugin (S2) be merged into the S1/S3 work to reach 6? What is the team size? The plan assumes 1–2 developers with AI assistants.
2. ~~**What "TypeScript: React/Next.js + Node" covers.**~~ **Resolved (2026-10-29):** one TypeScript pack, with framework and runtime as facets (next, react, vite, express, fastify). Plain React + Vite is in scope.
3. ~~**Email auth flavor.**~~ **Resolved (2026-10-30):** email + password (argon2id), no reset flow in the MVP; a GitHub login whose email matches a password account is refused, not linked. See ADR-0006.
4. ~~**Upload content boundary.**~~ **Resolved (2026-10-30):** relative paths and line numbers are uploaded by default (never code or secret values); `--redact-paths` hashes paths. See docs/privacy.md.
5. **Hosting and deploy target** *(partly resolved 2026-10-30: the SPA's required headers, fallback, and caching are in docs/deploy/frontend-headers.md; the host and domain are still open)* for the backend, frontend, and Postgres (Fly.io, Render, AWS, a self-hosted VPS?) and the domain. Should the backend serve the SPA, or does a CDN serve it?
6. **Pack registry semantics in the MVP.** Should the CLI only list and download packs on explicit request, or never use the registry in the MVP? The plan's choice: the endpoint exists and the CLI uses embedded packs only. Is pack signing needed before remote packs are allowed?
7. ~~**Hook failure policy.**~~ **Resolved (2026-10-30):** block on detected secrets, failing checks, and high/critical vulnerabilities; warn and allow when the hook cannot run (bad input, missing tool, internal error). See ADR-0004.
8. ~~**Codex enforcement.**~~ **Resolved (2026-10-30):** keep opt-in `--git-hooks`; it never overwrites a foreign hook and refuses when `core.hooksPath` is set. See ADR-0004.
9. **Monorepo support in user projects.** Root-only plus one workspace level (the plan), or full support for pnpm/Turbo/Go workspaces with per-package config? *Update (2026-10-30, S6 dogfooding):* only root detection exists. On this repository (`go.work` plus `frontend/`), `init` detects nothing at the root, and per-module runs report the root-level `.env.example` and `.golangci.yml` as missing. Per-module runs work today; documented as a known limitation for v0.1.0. See ADR-0008. *Resolved (2026-10-31):* root plus one workspace level, as planned (ADR-0009). `init` on this repository detects all four packages.
10. ~~**Frontend UI kit.**~~ **Resolved (2026-10-30):** hand-written components on CSS design tokens, with a native `<dialog>` instead of Radix (Radix injects `<style>` tags, which the CSP blocks). No brand yet. See ADR-0007.
11. **Naming and distribution.** GitHub org and module path (`github.com/<org>/seniorkit`), the Homebrew tap name, and the license (MIT/Apache-2.0 for the CLI and packs? Is the backend open source?). *Defaults in place (2026-10-30), pending confirmation:* `github.com/burhon97/seniorkit`, Homebrew cask in `burhon97/homebrew-tap`, and Apache-2.0 for the whole repository (backend included). A release needs the repository to be public.
12. ~~**Relationship between `CLAUDE.md` and `AGENTS.md`.**~~ **Resolved (2026-10-29):** two fully rendered, self-contained files from the one rule model. No `@AGENTS.md` import.
13. **Minimum supported versions.** Go (1.23+?), Node (20 LTS+?), Next.js (14+?). *Partly resolved (2026-10-30):* the plugin and generated files target Claude Code 2.1.314, pinned as test schemas; project language/framework minimums are still open.
14. ~~**Router choice for the backend.**~~ **Resolved (2026-10-30):** stdlib `net/http` ServeMux with the oapi-codegen strict server. See ADR-0006.
