# ADR-0006: Backend API: spec-first, stdlib router, opaque refresh tokens

- Status: superseded by ADR-0034
- Date: 2026-10-30

## Context

The backend stores accounts and uploaded audit metadata. It is small, but it holds credentials and
other people's project details, so the defaults must be the secure ones and easy to verify.

## Decision

- **Spec first.** `backend/api/openapi.yaml` (OpenAPI 3.0.3: oapi-codegen does not fully support
  3.1) is the contract. oapi-codegen generates a strict server for the stdlib `net/http` ServeMux
  (OQ14), and a kin-openapi request validator rejects anything off-spec before a handler runs.
  sqlc generates the queries. `make gen-check` fails CI when generated code is stale, and Redocly
  lints the spec.
- **Errors** are RFC 9457 problem details. Field errors name the field and the rule, never the
  submitted value.
- **Sessions:** a 15-minute HS256 access token in memory on the client, and an opaque refresh token
  in an `HttpOnly; Secure; SameSite=Strict` cookie scoped to `/v1/auth`, rotated on every use with
  reuse detection per token family.
- **Passwords:** argon2id; email and password without reset in the MVP (OQ3). GitHub sign-in uses
  state and PKCE and never auto-links to an existing password account.
- **API keys** are separate credentials that can only upload; dashboard routes refuse them.
- **Uploads** are validated against the frozen `audit-report.v1.json`, embedded in both the CLI
  and the backend with drift tests against `/schemas`. Paths are uploaded by default; `--redact-paths`
  hashes them (OQ4).
- **Pack registry:** the API publishes the packs compiled into its build at startup (idempotent),
  as deterministic `.tar.gz` archives with a SHA-256 digest.
- **Composition** lives in `internal/app`, so the binary and the integration tests (testcontainers,
  real Postgres) run the same middleware chain.

## Consequences

- No refresh without a cookie: non-browser clients use API keys.
- In-memory rate limiting is per instance; a multi-instance deploy needs the proxy or a shared store
  (S6).
- Integration tests need Docker.
