# Changelog

All notable changes to SeniorKit. The CLI, the packs, and the plugin share one version.
Format: [Keep a Changelog](https://keepachangelog.com/en/1.1.0/); versions follow [SemVer](https://semver.org/).

## [Unreleased]

### Added

Everything below is the first release.

- **`seniorkit init`** detects a TypeScript (Next.js, React + Vite, Express, Fastify), Go, or Python (Django, FastAPI, Flask with uv, Poetry, or pip) project and generates a lean `CLAUDE.md` and `AGENTS.md`, role-based senior subagents and skills in `.claude/`, and Claude Code hooks. Every change is shown as a diff first; nothing is written without confirmation or `--yes`. Text outside the managed blocks is never modified.
- **Role-based senior subagents with skills:** each detected side of the project gets a senior/staff developer and reviewer (`frontend-dev`, `frontend-reviewer`, `backend-dev`, `backend-reviewer`), plus `security-reviewer`, `test-writer`, and `qa-engineer` for the whole project; a project with no detected side gets `developer` and `code-reviewer`. In a monorepo each side's agents carry only that side's packages, rules, and commands. Each agent lists its role's skills and loads only the ones a task needs with the `Skill` tool. Packs now ship a senior skill set per role: frontend architecture, data, performance, accessibility, testing, and security; backend API endpoints, migrations, errors and observability, concurrency, testing, and security for TypeScript, Go, and Python.
- **QA agent:** `qa-engineer` tests the running application the way users do: it starts the app, walks each flow and endpoint (happy paths, invalid and boundary input, auth, error states, keyboard and screen-reader access, phone-sized layouts, double submits), runs the existing checks, and reports reproducible bugs with severity and steps, plus the regression tests to add. It never edits code and uses browser tools when the session has them. QA skills per side: `typescript-frontend-qa`, `typescript-backend-qa`, `go-api-qa`, and `python-api-qa`.
- **Business logic:** `/seniorkit:business` records what the product does, its users and roles, core concepts, workflows, and business rules (`BR-n`) in `docs/business.md`, a file the user owns. It asks in plain language, reads the code so it never asks what the code already answers, and when the user is not sure it proposes options with a recommendation and marks unconfirmed ones as assumptions. `/seniorkit:init` does it as part of setup: in an empty project it asks, reusing the project description; in an existing project it first learns the business from the whole codebase, drafts the file with each inferred statement marked "(from code)", and asks only about gaps; when the file exists, it reports drift between the file and the code. While coding, Claude keeps the file current: a change to the business logic updates `docs/business.md` in the same change, and reviewers flag behavior changes that skip it. When the file exists, CLAUDE.md imports it (`@docs/business.md`), AGENTS.md points to it, and each agent uses it for its role: developers follow the rules and ask before changing one, reviewers flag code that breaks a rule, security-reviewer checks access against the roles, test-writer tests each rule, and qa-engineer reports a result per rule. Without it, agents ask the user instead of guessing business rules.
- **Business first in a new project:** in an empty folder, `/seniorkit:init` now starts with the idea and the business logic (users, workflows, rules), helping with suggestions whenever the user is unsure, and only then chooses the stack from what the business needs. It asks technical questions in everyday words, each with "Not sure, recommend one", and explains the recommended stack for people who do not code: what each part does for their business and which rules it supports. The confirmed business draft is saved to `docs/business.md` right after the starter is created.
- **Fewer tokens, shorter replies:** agents no longer repeat the rules and commands from CLAUDE.md (subagents already load it) and no longer preload every skill of their role; they load only the skill a task needs. A typical agent run drops from about 4,000-5,000 tokens to about 1,000. Agent descriptions are shorter, which saves tokens in every session. A new "Communication" block in CLAUDE.md and AGENTS.md, and every agent report and plugin command, ask for short replies in plain words: result first, technical terms explained, no filler.
- **`seniorkit update`** shows what changed in the stack and refreshes the generated config, keeping your own rules and any block you edited by hand.
- **Enforcement hooks** block writes and commits that contain secrets, commits whose lint or tests fail, and dependency changes with known vulnerabilities. `--git-hooks` installs the same checks as a git pre-commit hook for Codex and other tools.
- **`seniorkit audit`** scores security, AI setup, and quality from 0 to 100 with 52 checks (pattern, manifest, and Go AST checks), lists what to fix first, and supports `--fail-under` for CI and suppressions with a required reason. Nothing leaves your machine.
- **`seniorkit audit --upload`** (opt-in) sends the report's metadata, never source code, to the dashboard after showing exactly what will be sent. `--redact-paths` hashes file paths.
- **`seniorkit doctor`** checks the binary, the hooks, the config, and the tools the checks need.
- **Claude Code plugin** with `/seniorkit:init`, `/seniorkit:update`, `/seniorkit:audit`, and `/seniorkit:doctor`. In an empty folder, `/seniorkit:init` asks about the project you want to build, recommends a stack (Go, Next.js, React + Vite, Express, FastAPI, Django, or Flask) with its reasons, creates a minimal starter after you confirm, and then sets up SeniorKit for it.
- **Dashboard** to sign up with email or GitHub, manage CLI API keys, and follow project scores and findings, with a copy-ready fix prompt for each finding.
- **Monorepos:** packages declared in `go.work`, package.json `workspaces`, or `pnpm-workspace.yaml` (or top-level packages when the root has no manifest) are detected one by one. `CLAUDE.md` lists each package's commands, and the hooks and audit checks run per package ([ADR-0009](docs/adr/0009-monorepo-workspaces.md)).
- **CI outputs:** `seniorkit audit --format sarif` for GitHub code scanning, `--format markdown` for a job summary, and `-o FILE`. Neither copies code ([ci.md](docs/ci.md)).
- **Baselines:** `--write-baseline FILE` records the current findings, and `--baseline FILE --fail-on-new medium` fails CI only on findings a change introduces. Findings are matched by a fingerprint of the check, file, and flagged line, so moving code doesn't make old findings new ([ADR-0010](docs/adr/0010-ci-outputs-and-baselines.md)).
- **Python pack:** detection of the framework, package manager, ORM, migrations, tests, and linters; rules and commands that use the package manager (`uv run pytest`); hooks that run Ruff, mypy, pytest, and `pip-audit`; and 16 Python checks, from SQL built with f-strings to Django `DEBUG = True` ([ADR-0011](docs/adr/0011-python-pack.md)).
- **Cursor:** the `ai.legacy-cursorrules` check reports a deprecated `.cursorrules` file; Cursor reads the generated `AGENTS.md`.
- **Packs** are declarative: a new stack is a `pack.yaml` and templates ([pack-authoring.md](docs/pack-authoring.md)).

### Security

- Signed (cosign, keyless), reproducible release builds with an SBOM per archive ([releasing.md](docs/releasing.md#verifying-a-release)).
- Pre-release hardening, fuzzing, and dogfooding results: [ADR-0008](docs/adr/0008-s6-hardening.md) and [frontend-review.md](docs/security/frontend-review.md).

### Known limitations

- Monorepo support covers one workspace level, and rules outside the commands section apply to the whole repository.
- TypeScript and Python checks are pattern-based, not type-aware; heuristic checks carry a lower confidence.
