# ADR-0009: Monorepo workspaces

- Status: accepted
- Date: 2026-10-31

## Context

Detection read only the project root (SPRINT_PLAN OQ9). In a monorepo without a root `package.json` or `go.mod`, such as this repository (`go.work` with three Go modules, plus `frontend/`), `init` detected nothing. Running SeniorKit in each package gave each its own `CLAUDE.md`, and the audit reported root-level config (`.golangci.yml`, `.env.example`) as missing. The plan promised the root plus one workspace level.

## Decision

- **Discovery.** Workspace packages are the directories named by `go.work` `use`, package.json `workspaces` (an array or `{packages}`, `!` negations honored), and `pnpm-workspace.yaml` `packages`. When the root has no manifest of its own, each top-level directory with a `package.json` or `go.mod` is a package too. A package must have one of those manifests and stay inside the root. One level only: a package's own workspace declarations are ignored. At most 64 packages.
- **Detection** runs every pack against each package with paths relative to it (`FileIndex.Sub`). `packs` and `facets` in the output are the union; `workspaces` lists each package with its own packs and facets. A project where only the root matches stays a single-package project, so nothing changes for one.
- **Shared config.** Tools such as golangci-lint and ESLint look for their config in parent directories. The new `config_file` condition matches in the package or at the repository root, and `absent_file` checks accept a file at the root.
- **One set of files at the root.** `CLAUDE.md`, `AGENTS.md`, and `.claude/` stay at the repository root, with rules selected from the union. Only the commands section is per package: each package's commands under "In `dir/`", rendered from that package's facets (its package manager and scripts), with guidance such as "run the checks before calling a task done" once.
- **Hooks run in each package.** `state.json` records the workspaces. The pre-commit hook runs each package's verify commands in its directory, and a dependency audit runs when that package's manifest or lockfile changes. The directory comes from a repository file, so it must resolve inside the root, through symlinks, or the hook refuses.
- **Audit.** Pattern checks scan the whole repository as before. Package-level checks (`json_path_missing`, `manifest_dep`, `absent_file`, `absent_regex`, missing lockfile, missing `.env.example`) run per package, and their findings name the package's files. A package may share the root's lockfile or `.env.example`.
- The audit report format is unchanged: reports carry the union of packs and facets.

## Consequences

- `seniorkit init` at the root of this repository produces a 99-line `CLAUDE.md` and scores 100, keeping the existing custom agents (S6-T10).
- A package that is not declared and sits two or more levels deep (without a root manifest) is not found; declare it in the workspace file.
- Rules outside the commands section come from the union, so a rule for one package's stack (for example Prisma) applies to the whole file. Per-package rule files are left for later.
- Skills render commands without a directory; the commands section of `CLAUDE.md` gives the directory.
