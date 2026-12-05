# Quick start

SeniorKit runs entirely on your machine. There is no account, sign-up, or server: install it, add it to Claude Code or Codex, and use it. Your code and audit reports never leave your machine.

## 1. Install the CLI

On macOS or Linux:

```sh
curl -fsSL https://burhon97.github.io/seniorkit/install.sh | sh
seniorkit version
```

It installs the latest release in `~/.local/bin` after checking its checksum, and says how to add that folder to your `PATH` if it is not there yet.

On Windows, in PowerShell:

```powershell
irm https://burhon97.github.io/seniorkit/install.ps1 | iex
seniorkit version
```

It installs the latest release in `%LOCALAPPDATA%\Programs\seniorkit` after checking its checksum, and adds that folder to your user `PATH` (`SENIORKIT_NO_PATH=1` leaves it alone). Terminals that were already open need a restart to find `seniorkit`.

To build it yourself, install from source (Go 1.27 or newer):

```sh
go install github.com/burhon97/seniorkit/cli/cmd/seniorkit@latest
seniorkit version
```

## 2. Add SeniorKit to your AI tool

```sh
seniorkit setup
```

It sets up the tools installed on your computer:

- **Codex:** installs SeniorKit's commands as skills in `~/.agents/skills`. In Codex, type `$seniorkit-init`, `$seniorkit-plan`, `$seniorkit-build`, and so on.
- **Claude Code:** prints the two commands that add the plugin. Type them in Claude Code:

  ```text
  /plugin marketplace add burhon97/seniorkit
  /plugin install seniorkit@seniorkit
  ```

  Then use `/seniorkit:init`, `/seniorkit:plan`, `/seniorkit:build`, and so on.

Each command shows you the planned changes and asks before writing anything.

## 3. Generate your AI setup

In your AI tool, run `/seniorkit:init` (Claude Code) or `$seniorkit-init` (Codex). Or, from your project root in a terminal:

```sh
seniorkit init
```

SeniorKit detects your stack (TypeScript with React, React Native or Expo, Next.js, Vue, Nuxt, Angular, Svelte, SvelteKit, or Node with Express, Fastify, or NestJS; Go; Python with Django, FastAPI, or Flask, managed by uv, Poetry, or pip; Java with Spring Boot, Quarkus, or Micronaut, built with Maven or Gradle; C or C++ built with CMake, Make, or Meson; C# on .NET, including ASP.NET Core; Rust built with Cargo; PHP with Laravel, Symfony, Slim, or WordPress; Kotlin with Spring Boot, Ktor, Android, or Kotlin Multiplatform; Swift and Objective-C with SwiftPM, Vapor, or Xcode; Dart with Flutter, Dart Frog, Shelf, or Serverpod; or Solidity with Foundry or Hardhat; plus GitHub Actions workflows, GraphQL APIs and clients, HTML pages and templates, CSS, SCSS, and Sass, Bash, Zsh, and PowerShell scripts, and SQL migrations, stored procedures, and dbt models in any project), shows a diff of every file, and writes only what you approve. Your own text outside the SeniorKit blocks is never changed. Run `seniorkit update` after your stack changes.

**Claude Code or Codex: SeniorKit works it out.** Started from Claude Code, it writes `CLAUDE.md`, `AGENTS.md`, and `.claude/settings.json` (hooks). Started from Codex, it writes `AGENTS.md` and `.codex/hooks.json`. It also writes a built-in agent for each member of the team in `.claude/agents/` (Codex: `.codex/agents/`); `/seniorkit:init` (or `$seniorkit-init`) then looks on the web for better agents and for skills and installs the ones you approve (skills in `.claude/skills/`, Codex: `.agents/skills/`). A project set up for one tool keeps it when the other runs init, so a team can use both. From a plain terminal it uses the tools the project already has, else the ones installed. `--agent claude|codex|both` chooses yourself.

In Codex, the hooks that block secrets and failing checks run only after two approvals. First, trust the project when Codex asks on opening the folder (or run `codex --trust` there once): Codex ignores an untrusted project's `.codex/` folder, hooks and agents included. Then type `/hooks` in Codex and approve SeniorKit's hooks. `seniorkit doctor` warns when the project is not trusted. If Codex's sandbox stops `seniorkit init`, run `seniorkit init --yes --agent codex` in a terminal: without `--agent`, a terminal sets up every AI tool installed.

The AI tool hooks recognize a commit from the command the agent runs: `git commit` in its usual forms, through `sh -c`, `eval`, `sudo`, or a `git -c alias.x=commit` alias. A commit made some other way (a script, `python -c`, another program) does not look like one. To check every commit whatever makes it, also install git's own pre-commit hook with `seniorkit init --git-hooks`.

In a monorepo, run it once at the repository root. Packages declared in `go.work`, package.json `workspaces`, `pnpm-workspace.yaml`, or uv's `[tool.uv.workspace]` are detected one by one, and the rules file lists each package's commands.

**Developer or not?** The first time, init asks whether you write code, and every SeniorKit command remembers it. A developer is also asked the technical questions (stack, database, architecture) and can review each diff, agent, and skill. A non-developer is asked only about the business: SeniorKit makes the technical choices, names each one in a line, and asks one plain yes or no. Either way, it always asks before anything that costs money, cannot be undone, loses data, or weakens security. Change it any time with `seniorkit config set audience developer` (or `non-developer`, or `auto` to let it adapt); add `--local` to set it for one project only.

## 4. Audit your project

```sh
seniorkit audit
```

You get a score for security, AI setup, and quality, plus the fixes to make first. Use `--fail-under 80` to fail a CI job below a score.

## Upgrading

```sh
seniorkit upgrade --check   # is there a newer release?
seniorkit upgrade           # install it
```

`seniorkit upgrade` downloads the latest release for your computer from GitHub, verifies its Sigstore signature (made by this repository's release workflow, checked inside SeniorKit, no cosign needed) and its checksum, and replaces the binary; nothing changes unless every check passes. `--version v0.1.0` installs a specific release, also to go back. It is the only command that uses the network on its own, and only when you run it; it sends nothing about your code. Then run `seniorkit setup` to refresh SeniorKit's commands in Codex, and `seniorkit update` in each project. A Homebrew install upgrades with `brew upgrade seniorkit`, a Go one with `go install …@latest`.

## Missing tools

The commit checks call your stack's tools (for example Maven, govulncheck, or pip-audit). When one is missing, the check is skipped with a warning. To install it:

```sh
seniorkit doctor --fix            # asks before each install and shows the exact command
seniorkit doctor --fix --tool mvn # only Maven (and nothing else)
```

SeniorKit installs only with your OK, using Homebrew, winget, `go install`, npm, pipx, or uv, whichever you have. When none fits, `seniorkit doctor` prints the tool's install link instead.
