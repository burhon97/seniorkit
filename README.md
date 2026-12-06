# SeniorKit

[![CI](https://github.com/burhon97/seniorkit/actions/workflows/ci.yml/badge.svg)](https://github.com/burhon97/seniorkit/actions/workflows/ci.yml)
[![License: Apache 2.0](https://img.shields.io/badge/License-Apache_2.0-blue.svg)](LICENSE)

Free and open source. No account, no sign-up, no server: install the CLI, add it to Claude Code or Codex, and use it from your AI assistant.

**Docs:** [burhon97.github.io/seniorkit](https://burhon97.github.io/seniorkit/)

Make AI coding assistants (Claude Code, OpenAI Codex) produce senior-level, secure code.

**Supported stacks**

- **TypeScript**: React, React Native and Expo, Next.js, Vue, Nuxt, Angular, Svelte, SvelteKit, Node (Express, Fastify, NestJS)
- **Go**
- **Python**: Django, FastAPI, Flask
- **Java**: Spring Boot, Quarkus, Micronaut (Maven or Gradle)
- **C and C++**: CMake, Make, Meson
- **C#**: .NET, ASP.NET Core
- **Rust** (Cargo): axum, Actix Web, CLIs, libraries
- **PHP** (Composer): Laravel, Symfony, Slim, WordPress plugins and themes
- **Kotlin**: Spring Boot, Ktor, Android, Kotlin Multiplatform
- **Swift and Objective-C**: SwiftPM packages, Vapor and Hummingbird servers, iOS and macOS apps
- **Dart**: Flutter apps, Dart Frog, Shelf, Serverpod servers
- **Solidity**: Foundry and Hardhat smart contracts, including upgradeable ones

**Add-on packs**, for the following inside any project:

- GitHub Actions workflows
- GraphQL schemas, servers, and clients
- HTML, CSS, SCSS, and Sass
- Bash, Zsh, and PowerShell scripts
- SQL (PostgreSQL, MySQL, SQL Server, Oracle, SQLite): migrations, PL/pgSQL, T-SQL, PL/SQL, dbt

**Everything else** (Ruby, Elixir, Scala, Haskell, Clojure, Zig, Terraform, and more) gets a generic pack.

Every project, in any language, gets the same universal engineering standard under its stack-specific rules, and an [agent team](docs/agent-team.md) built from the best agents and skills on the web for its stack.

- `seniorkit init`: detects your stack, generates a lean `CLAUDE.md`, `AGENTS.md`, and hooks, always through a diff you approve, and writes a built-in senior agent for each member of the team the project needs. `/seniorkit:init` then searches the web for better agents and for the skills each one needs, compares what it finds, and installs the best ones after you approve. SeniorKit installs no skills by itself; for Go and TypeScript frontends it carries a reviewed fallback set for the topics where the search finds nothing better, or for use without web search (`--bundled-skills all`).
- `seniorkit update`: refreshes that config as your project changes and keeps your own rules.
- `seniorkit audit`: scores your AI setup and security posture, with concrete fixes.
- `/seniorkit:optimize [scope]`: makes the project faster, smaller, and cheaper to build and run without changing what it does. `seniorkit optimize` measures a baseline and finds leads without AI; the agent team confirms and fixes the real bottlenecks, asks before risky changes, and proves each gain against the baseline. `seniorkit audit` (and `/seniorkit:audit`, `/seniorkit:deploy`) recommends it, with the areas to cover, when it finds leads.

> Status: early releases (0.x); see [CHANGELOG.md](CHANGELOG.md) for what each one changed.

## Install

```sh
# macOS and Linux
curl -fsSL https://burhon97.github.io/seniorkit/install.sh | sh
# or, with Go 1.27+:
go install github.com/burhon97/seniorkit/cli/cmd/seniorkit@latest
```

```powershell
# Windows (PowerShell)
irm https://burhon97.github.io/seniorkit/install.ps1 | iex
```

The install scripts download the release for your computer, check it against the release's checksums (and its signature when [cosign](https://docs.sigstore.dev/) is installed), and install without administrator rights: `seniorkit` in `~/.local/bin` on macOS and Linux, `seniorkit.exe` in `%LOCALAPPDATA%\Programs\seniorkit` on Windows, which is added to your user `PATH`. `SENIORKIT_VERSION=v0.1.0` picks a release and `SENIORKIT_INSTALL_DIR` another folder; on Windows, `SENIORKIT_NO_PATH=1` leaves `PATH` alone. Read them first if you like: [install.sh](frontend/public/install.sh), [install.ps1](frontend/public/install.ps1).

Later, `seniorkit upgrade` installs the newest release, and always verifies its signature and checksum first: nothing changes unless both pass.

Then add it to your AI assistant:

```sh
seniorkit setup
```

This adds SeniorKit's commands to Claude Code and Codex. Open your project in either one and run `/seniorkit:init` (Claude Code) or `$seniorkit-init` (Codex). SeniorKit detects which tool it runs in and sets the project up for it.

Claude Code users can also install the plugin directly from this repository:

```
/plugin marketplace add burhon97/seniorkit
/plugin install seniorkit@seniorkit
```

Release archives for macOS, Linux, and Windows are signed; see [how to verify them](docs/releasing.md#verifying-a-release). Then follow the [quick start](docs/quick-start.md).

## Documentation

The same docs are on the [docs site](https://burhon97.github.io/seniorkit/), built from these files.

| Doc | What |
|---|---|
| [Quick start](docs/quick-start.md) | Install, generate your AI setup, audit, and track scores |
| [Command reference](docs/commands.md) | Every command, flag, and exit code (generated) |
| [Audit checks](docs/checks.md) and [scoring](docs/scoring.md) | What `audit` looks for and how the score is computed |
| [CI](docs/ci.md) | SARIF for code scanning, job summaries, and baselines that gate only new findings |
| [Agent team](docs/agent-team.md) | How SeniorKit decides the team and how agents and skills are found on the web, reviewed, and installed |
| [Writing a pack](docs/pack-authoring.md) | Add a stack without touching the core |
| [Plugin](plugin/README.md) | The Claude Code plugin |
| [Releasing](docs/releasing.md) | For maintainers |

## Repository layout

| Path | What |
|---|---|
| `cli/` | Go CLI (`seniorkit`), a single static binary |
| `packs/` | Stack packs (detection, rules, templates, checks), embedded into the CLI |
| `plugin/` | Claude Code plugin (slash commands that call the CLI) |
| `frontend/` | The docs site: React + Vite, renders `docs/` and `plugin/README.md`, deployed to GitHub Pages |
| `schemas/` | JSON Schemas shared between the CLI and plugin |
| `docs/` | User docs and ADRs |

## Development quick start

Requirements: Go 1.27.3+ and golangci-lint v2. For the docs site: Node 24+ and pnpm 11.

1. `make build-cli && ./bin/seniorkit version`.
2. `make lint test` runs every linter and test suite (CI runs the same).
3. `make verify-mvp` checks the success criteria against every fixture in `testdata/fixtures`.
4. `make site` runs the docs site at http://localhost:5173. Edit the Markdown in `docs/`; the site picks it up.

Run `make help` for all targets. See [CONTRIBUTING.md](CONTRIBUTING.md) before opening a pull request.

## Privacy and security

- SeniorKit runs locally. It has no accounts and sends nothing anywhere: your code and audit reports stay on your machine.
- Never commit secrets. CI runs gitleaks on the full history, and govulncheck on every PR and weekly.
- Found a vulnerability? Please report it privately, as described in [SECURITY.md](SECURITY.md).

## License

[Apache License 2.0](LICENSE).
