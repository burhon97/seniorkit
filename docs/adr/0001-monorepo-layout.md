# ADR-0001: Monorepo with three Go modules and a pnpm frontend

- Status: accepted
- Date: 2026-10-29

## Context

SeniorKit ships a static CLI binary, a Claude Code plugin, stack packs, a Go API,
and a React frontend. The CLI must embed the packs with `go:embed`, and the CLI
must stay installable with `go install`. `go:embed` cannot reference files
outside the embedding package's module directory, so `/cli` cannot embed `../packs`.

## Decision

- One repository, with three Go modules tied together by `go.work`:
  - `github.com/burhon97/senior-kit/cli`: the `seniorkit` binary.
  - `github.com/burhon97/senior-kit/packs`: pack definitions plus `embed.go`, which exports `packs.FS`.
  - `github.com/burhon97/senior-kit/backend`: the API server and migrations.
- The CLI requires the packs module. Until the packs module is tagged, `cli/go.mod`
  carries `replace github.com/burhon97/senior-kit/packs => ../packs`.
- The backend never imports the CLI or the packs. Shared contracts live in `/schemas`
  as JSON Schema, and each side validates against them.
- The frontend is a standalone pnpm project in `/frontend`, with no JS workspace,
  because there is only one JS package.
- The Go toolchain is pinned with a `toolchain` directive in every `go.mod` and in `go.work`.
  It is raised whenever govulncheck reports a fixed standard-library vulnerability.

## Consequences

- Adding a stack touches only `/packs` (plus a line in `embed.go`'s directive).
- `go install …/cli/cmd/seniorkit@vX` does not work while the `replace` directive exists.
  S6-T2 removes it: release tags `packs/vX` first, then `cli/vX` requiring it.
- Each Go module is linted, tested, and scanned independently in CI.
