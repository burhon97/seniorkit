# SeniorKit

Make AI coding assistants (Claude Code, OpenAI Codex) produce senior-level, secure code. Supports TypeScript (React, React Native and Expo apps, Next.js, Vue, Nuxt, Angular, Svelte, SvelteKit, Node with Express, Fastify, or NestJS), Go, Python (Django, FastAPI, Flask), Java (Spring Boot, Quarkus, Micronaut with Maven or Gradle), C and C++ (CMake, Make, or Meson), C# (.NET, ASP.NET Core), Rust (Cargo: axum, Actix Web, CLIs, libraries), PHP (Composer: Laravel, Symfony, Slim, WordPress plugins and themes), Kotlin (Spring Boot, Ktor, Android, Kotlin Multiplatform), Swift and Objective-C (SwiftPM packages, Vapor and Hummingbird servers, iOS and macOS apps), Dart (Flutter apps, Dart Frog, Shelf, and Serverpod servers), and Solidity (Foundry and Hardhat smart contracts, including upgradeable ones). Add-on packs cover GitHub Actions workflows, GraphQL schemas, servers, and clients, the HTML, CSS, SCSS, and Sass, the Bash, Zsh, and PowerShell scripts, and the SQL (PostgreSQL, MySQL, SQL Server, Oracle, SQLite: migrations, PL/pgSQL, T-SQL, PL/SQL, dbt) inside any of them. Code in other languages (Ruby, Elixir, Scala, Haskell, Clojure, Zig, Terraform, and more) gets a generic pack. Every project, in any language, gets the same universal engineering standard under its stack-specific rules, and an [agent team](docs/agent-team.md) built from the best agents and skills on the web for its stack.

- `seniorkit init`: detects your stack, generates a lean `CLAUDE.md`, `AGENTS.md`, and hooks, always through a diff you approve, and writes a built-in senior agent for each member of the team the project needs. `/seniorkit:init` then searches the web for better agents and for the skills each one needs, compares what it finds, and installs the best ones after you approve. SeniorKit installs no skills by itself; for Go and TypeScript frontends it carries a reviewed fallback set for the topics where the search finds nothing better, or for use without web search (`--bundled-skills all`).
- `seniorkit update`: refreshes that config as your project changes and keeps your own rules.
- `seniorkit audit`: scores your AI setup and security posture, with concrete fixes.
- `/seniorkit:optimize [scope]`: makes the project faster, smaller, and cheaper to build and run without changing what it does. `seniorkit optimize` measures a baseline and finds leads without AI; the agent team confirms and fixes the real bottlenecks, asks before risky changes, and proves each gain against the baseline. `seniorkit audit` (and `/seniorkit:audit`, `/seniorkit:deploy`) recommends it, with the areas to cover, when it finds leads.

> Status: v0.1.0 is being prepared ([CHANGELOG.md](CHANGELOG.md)). See [SPRINT_PLAN.md](SPRINT_PLAN.md) for the MVP plan.

## Install

```sh
brew install burhon97/tap/seniorkit
# or, with Go 1.27+:
go install github.com/burhon97/senior-kit/cli/cmd/seniorkit@latest
```

Then run `seniorkit setup` to add SeniorKit's commands to Claude Code and Codex. SeniorKit detects which of them it runs in and sets the project up for that tool (`/seniorkit:init` in Claude Code, `$seniorkit-init` in Codex).

Release archives for macOS, Linux, and Windows are signed; see [how to verify them](docs/releasing.md#verifying-a-release). Then follow the [quick start](docs/quick-start.md).

## Documentation

| Doc | What |
|---|---|
| [Quick start](docs/quick-start.md) | Install, generate your AI setup, audit, and track scores |
| [Command reference](docs/commands.md) | Every command, flag, and exit code (generated) |
| [Audit checks](docs/checks.md) and [scoring](docs/scoring.md) | What `audit` looks for and how the score is computed |
| [CI](docs/ci.md) | SARIF for code scanning, job summaries, and baselines that gate only new findings |
| [Privacy](docs/privacy.md) | Exactly what `audit --upload` sends, and what it never sends |
| [Agent team](docs/agent-team.md) | How SeniorKit decides the team and how agents and skills are found on the web, reviewed, and installed |
| [Writing a pack](docs/pack-authoring.md) | Add a stack without touching the core |
| [Plugin](plugin/README.md) | The Claude Code plugin |
| [Security](docs/security/threat-model.md) | Threat model and security reviews |
| [Deploying](docs/deploy/backend.md) and [releasing](docs/releasing.md) | For maintainers |

## Repository layout

| Path | What |
|---|---|
| `cli/` | Go CLI (`seniorkit`), a single static binary |
| `packs/` | Stack packs (detection, rules, templates, checks), embedded into the CLI |
| `plugin/` | Claude Code plugin (slash commands that call the CLI) |
| `backend/` | Go API: accounts, API keys, audit report history, pack registry |
| `frontend/` | React + Vite dashboard, organized with Feature-Sliced Design |
| `schemas/` | JSON Schemas shared between the CLI, backend, and plugin |
| `docs/` | User docs and ADRs |

## Development quick start

Requirements: Go 1.27.3+, Node 24+, pnpm 11, Docker, golangci-lint v2.

1. `cp .env.example .env`. If ports 5432, 8080, or 5173 are taken, change the `*_HOST_PORT` values.
2. `make dev` starts Postgres, runs migrations, and starts the backend and the frontend dev server.
3. `curl localhost:8080/healthz` should return `{"status":"ok"}`. The frontend is at http://localhost:5173.
4. `make lint test` runs every linter and test suite (CI runs the same).
5. `make build-cli && ./bin/seniorkit version`.

Run `make help` for all targets.

## Security

- Never commit secrets. Only `.env.example` is tracked. CI runs gitleaks on the full history.
- Dependencies are scanned with govulncheck and `pnpm audit` on every PR and weekly.
- The CLI never uploads source code. Report uploads are opt-in and contain audit metadata only.

## License

[Apache License 2.0](LICENSE).
