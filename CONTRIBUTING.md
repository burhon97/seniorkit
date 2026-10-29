# Contributing

1. Read [SPRINT_PLAN.md](SPRINT_PLAN.md). Every change maps to a task ID (e.g. `S1-T4`). Put the ID in the PR title.
2. Branch from `main`. CI (`ci-ok`) and `security` must be green to merge.
3. Run `make lint test` before pushing.
4. Architecture decisions go in `docs/adr/` (copy `0000-template.md`).

## Conventions

- **Go:** standard layout (`cmd/`, `internal/`), `log/slog`, errors wrapped with `%w`, table-driven tests, `-race` clean. No SQL built from strings: use sqlc with parameters.
- **Frontend:** Feature-Sliced Design. Layers import only downward (`app → pages → widgets → features → entities → shared`), and slices are imported only through their `index.ts`. `pnpm lint` and `pnpm lint:guards` enforce this.
- **Dependency install scripts** are denied by default (`frontend/pnpm-workspace.yaml`). Allow one only after reading what it runs.
- **Secrets:** never in code, tests, or fixtures, except the fake ones in the allowlisted fixture paths of `.gitleaks.toml`.
