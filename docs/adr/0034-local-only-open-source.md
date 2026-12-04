# ADR-0034: Local-only and open source: no accounts or backend; the frontend becomes a docs site

- Status: accepted
- Date: 2026-12-03

## Context

SeniorKit shipped a backend API (ADR-0006) and a web dashboard (ADR-0007) for accounts, API keys, and a history of uploaded audit reports. Everything users need, setting up Claude Code and Codex, auditing, and the enforcement hooks, already runs locally in the CLI and plugin. Accounts add sign-up friction, a service to run and secure, and a privacy question, for a feature few users need.

## Decision

SeniorKit is open source under Apache 2.0 and runs only on the user's machine. The `backend/` directory (and its Postgres database), `seniorkit login`/`logout`, and `seniorkit audit --upload` (with `--print-payload`, `--redact-paths`, and `--project-name`) are removed. The `frontend/` keeps only a static docs site: a landing page and the repository's own Markdown docs (`docs/*.md`, `plugin/README.md`) rendered at build time, deployed to GitHub Pages. It has no accounts, API, or storage, and its CSP allows it to load and connect to nothing but itself. The CLI makes no network calls to a SeniorKit service. Users install the CLI, run `seniorkit setup`, and use SeniorKit from Claude Code or Codex.

## Consequences

- No sign-up: install and use.
- The docs site and the GitHub docs cannot drift apart: they are the same files.
- Score history is tracked in the user's own CI (baselines, SARIF, job summaries; see docs/ci.md) instead of a dashboard.
- A hosted service, if ever needed again, would be a separate, opt-in project.
- `projectId` in `.seniorkit/state.json` is no longer written; older files that have it still load.
