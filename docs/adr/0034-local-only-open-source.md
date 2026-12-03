# ADR-0034: Local-only and open source: no accounts, backend, or dashboard

- Status: accepted
- Date: 2026-12-03

## Context

SeniorKit shipped a backend API (ADR-0006) and a web dashboard (ADR-0007) for accounts, API keys, and a history of uploaded audit reports. Everything users need, setting up Claude Code and Codex, auditing, and the enforcement hooks, already runs locally in the CLI and plugin. Accounts add sign-up friction, a service to run and secure, and a privacy question, for a feature few users need.

## Decision

SeniorKit is open source under Apache 2.0 and runs only on the user's machine. The `backend/` and `frontend/` directories, `seniorkit login`/`logout`, and `seniorkit audit --upload` (with `--print-payload`, `--redact-paths`, and `--project-name`) are removed. The CLI makes no network calls to a SeniorKit service. Users install the CLI, run `seniorkit setup`, and use SeniorKit from Claude Code or Codex.

## Consequences

- No sign-up: install and use.
- Score history is tracked in the user's own CI (baselines, SARIF, job summaries; see docs/ci.md) instead of a dashboard.
- A hosted service, if ever needed again, would be a separate, opt-in project.
- `projectId` in `.seniorkit/state.json` is no longer written; older files that have it still load.
