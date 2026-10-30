# Threat model: backend (accounts, API keys, uploads)

Scope: the SeniorKit API (`backend/`) and the CLI's upload path. Method: STRIDE per component.
Each threat maps to a mitigation (and the test that proves it) or to an accepted risk.

## Assets

User accounts and sessions; CLI API keys; uploaded reports (paths and line numbers of a user's
project, see [privacy.md](../privacy.md)); the pack registry (code users run locally).

## Trust boundaries

Browser ↔ API (JWT + refresh cookie) · CLI ↔ API (API key) · API ↔ Postgres · API ↔ GitHub OAuth.

## Authentication and sessions

| STRIDE | Threat | Mitigation | Evidence |
|---|---|---|---|
| S | Password guessing | argon2id (64 MiB, t=3); per-IP limit of 10/min on sign-in and registration on top of the general limit; 12-character minimum | `auth_test.go`, `TestRateLimitRoutes` |
| D | Memory exhaustion through concurrent logins (64 MiB per hash) | At most 4 argon2id runs at once; waiting requests give up with their context (S6) | `TestHashSlotsBoundConcurrency` |
| S | Account enumeration through login | Unknown email, GitHub-only account, and wrong password give the same 401 body and run one argon2id verification each | `TestLoginFailuresLookAlike` |
| S | Forged or algorithm-confused JWT | HS256 only (`none`, HS384, other keys rejected), issuer and expiry required, 32-byte minimum key | `TestTokens`, `TestAccessTokenChecks` |
| S | Stolen refresh token | Opaque, stored as SHA-256, rotated on every use; replaying a used token revokes the whole family and is logged | `TestRefreshRotationAndReuseDetection` |
| I | Refresh token readable by scripts or sent widely | `HttpOnly; Secure; SameSite=Strict; Path=/v1/auth`; never in a response body | `TestRegisterLoginAndMe` |
| S | OAuth login CSRF / code interception | Random state in an HMAC-signed, HttpOnly, 10-minute cookie, compared on callback; PKCE S256 | `TestGitHubSignIn` (state mismatch, wrong verifier) |
| E | GitHub sign-in takes over a password account with the same email | No automatic linking: the callback refuses with `account_exists` (OQ3); only verified primary emails are accepted | `TestGitHubSignIn` |
| R | Disputed actions | Access log per request with request id, status, and client IP | `TestAccessLogOmitsSecrets` |

**Accepted:** registration reveals whether an email exists (409), as most products do; rate limiting
bounds enumeration. No password reset or MFA in the MVP (out of scope).

## API keys

| STRIDE | Threat | Mitigation | Evidence |
|---|---|---|---|
| I | Key leak from the database | Only SHA-256 hash and a 12-character display prefix stored; the key is shown once | `TestAPIKeysAndUpload` |
| I | Key leak through logs | Logs never include headers, cookies, query strings, or bodies | `TestSecretsNeverLogged` |
| E | A leaked CLI key reads the dashboard | Keys authenticate `POST /v1/reports` only; JWT routes reject them | `TestAPIKeysAndUpload` |
| D | Key used for flooding | Per-key rate limit (default 30/min) in addition to per-IP | `TestRateLimit` |
| S | Revoked key keeps working | Lookup filters `revoked_at IS NULL` on every request | `TestAPIKeysAndUpload` |
| I | Key at rest on the developer's machine | OS keychain; fallback file is 0600 | `credentials_test.go` |

Keys use the `sk_live_` prefix so SeniorKit's own secret scanner (and others) catch a committed key.

## Report uploads

| STRIDE | Threat | Mitigation | Evidence |
|---|---|---|---|
| I | Source code or secrets uploaded | Schema allowlist on the CLI and the server: unknown fields → 422; messages are fixed per check | `TestUploadRejectsNonAllowlistedContent`, `reportschema_test.go` |
| T | Injected absolute or `..` paths | Schema rejects them | same |
| E | IDOR: reading or writing another user's projects, reports, or keys | Every query is scoped by `user_id`; other users' ids return 404 | `TestCrossUserAccessIsNotFound` |
| T | Hijacking another user's project by its UUID | Upsert only updates rows owned by the caller; otherwise 409 | same |
| D | Oversized payloads | 1 MiB body limit (413), ≤ 2000 findings, string length limits in the schema | `TestUploadRejectsNonAllowlistedContent` |
| T | SQL injection | sqlc-generated, parameterized queries only | `make gen-check` (sqlc vet) |
| I | Stored XSS via report fields in the dashboard | The API returns JSON with `nosniff` and a `default-src 'none'` CSP; the dashboard must render report text as text (S5-T7) | S5 |

## Pack registry

| STRIDE | Threat | Mitigation | Evidence |
|---|---|---|---|
| T | Tampered archive in transit | `Digest: sha-256` header computed from the served bytes; listed checksums match | `TestPackRegistry` |
| T | Path traversal through pack id or version | Spec patterns (`^[a-z][a-z0-9_-]*$`, semver) validated before routing | `TestPackRegistry` |

**Accepted until signing (OQ6):** the CLI does not download packs at runtime yet; archives are not
signed.

## Infrastructure

| Threat | Mitigation |
|---|---|
| Slowloris and resource exhaustion | Server read/write/idle timeouts; pool limit 20; `statement_timeout` 10 s |
| Cross-origin abuse | CORS allowlist from config, no `*` (config rejects it), credentials only for listed origins |
| Clickjacking, sniffing, caching tokens | `X-Frame-Options: DENY`, `nosniff`, `Cache-Control: no-store` on `/v1/` |
| Panics leaking internals | Recover middleware returns a generic 500; details are logged |
| Rate-limit bypass with `X-Forwarded-For` | The header is read only from peers in `TRUSTED_PROXIES`, and then only its rightmost untrusted entry; IPv6 clients share a bucket per /64, and the limiter's memory is capped (S6, ADR-0008; `TestRealIP`, `TestLimiterBoundsMemory`) |
| Vulnerable dependencies | govulncheck and pnpm audit in CI, Dependabot. GO-2026-5932 (`golang.org/x/crypto`, no fix released) is in a module we require but in code we do not call: accepted, re-checked weekly |
