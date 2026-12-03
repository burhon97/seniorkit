# Contributing

Thanks for helping make SeniorKit better. Bug reports, new checks, and new stack packs are all welcome.

## Before you start

- For anything larger than a small fix, open an issue first so we can agree on the approach.
- Adding a language or framework? Read [Writing a pack](docs/pack-authoring.md): most stacks need no changes to the core.
- Architecture decisions go in `docs/adr/` (copy `0000-template.md`).

## Development

Requirements: Go 1.27.3+ and golangci-lint v2.

```sh
make build-cli      # builds bin/seniorkit
make lint test      # what CI runs
make verify-mvp     # checks every fixture in testdata/fixtures
```

If you change a command or flag, regenerate the command reference: `cd cli && go test ./internal/command -update`.

## Pull requests

1. Fork the repository and branch from `main`.
2. Keep each pull request to one change, with tests.
3. Add a line under `Unreleased` in [CHANGELOG.md](CHANGELOG.md) for anything users will notice.
4. CI (`ci-ok`) and `security` must be green to merge.

## Conventions

- **Go:** standard layout (`cmd/`, `internal/`), `log/slog`, errors wrapped with `%w`, table-driven tests, `-race` clean.
- **Privacy:** SeniorKit runs locally and has no accounts. Do not add telemetry or network calls that send user code or reports anywhere.
- **Secrets:** never in code, tests, or fixtures, except the fake ones in the allowlisted fixture paths of `.gitleaks.toml`.

By contributing, you agree that your contributions are licensed under the [Apache License 2.0](LICENSE), and to follow the [Code of Conduct](CODE_OF_CONDUCT.md).
