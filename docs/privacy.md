# Privacy: what SeniorKit uploads

**Nothing leaves your machine unless you run `seniorkit audit --upload` and confirm.** `init`,
`update`, `audit`, `doctor`, and every hook run locally and send nothing. There is no telemetry.

## What an upload contains

An upload is one audit report ([`schemas/audit-report.v1.json`](../schemas/audit-report.v1.json))
plus a project id and name:

| Field | Example | Notes |
|---|---|---|
| project id | `b2e0…8cf1` | A random UUID generated on your first upload and kept in `.seniorkit/state.json`. |
| project name | `go-api` | The directory name, or `--project-name`. |
| score | `44`, per category | |
| detected stack | `go`, `router: chi` | Pack ids and facets. |
| findings | `go.shell-exec`, `high`, `internal/admin/admin.go:12` | Check id, severity, confidence, **relative file path, line number**, a fixed message, and the fix text. |
| suppressions | check id, path, line, your reason | |
| checks run | ids and titles | So a missing finding means "checked and clean". |
| tool version, time | `v0.1.0`, `2026-10-30T12:00:00Z` | |

## What it never contains

- **Source code**: no lines, snippets, or excerpts. Messages are fixed per check, never built from
  your code.
- **Secret values**: a hardcoded-secret finding names the kind of secret and its location only, not
  even a redacted prefix.
- Absolute paths, your username, hostname, git remote, or environment variables.
- **Finding fingerprints** and baseline states. A fingerprint hashes the flagged line, so it
  stays in your local reports, SARIF, and baseline files and is removed from uploads
  ([ci.md](ci.md#baselines-adopt-without-fixing-everything-first)).

These limits are enforced twice: the CLI validates the payload against the schema before sending,
and the server rejects any field the schema does not list (`422`), any absolute or `..` path, and
anything over the size limits.

## Seeing and limiting it

- `seniorkit audit --print-payload` prints the exact JSON and sends nothing.
- Before every upload the CLI lists what will be sent and asks (or needs `--yes`).
- `--redact-paths` replaces each file path with a stable hash (`redacted/1a2b3c4d5e6f`): the
  dashboard can still group findings by file without learning file names.

## Accounts and deletion

The server stores your email, a password hash (argon2id) or GitHub identity, API key hashes (never
the keys), and the reports you uploaded. Revoking an API key takes effect on the next request.
The MVP API has no self-service project or account deletion yet; the database deletes a user's
projects and reports with the account (cascading delete), and deletion endpoints are planned.
