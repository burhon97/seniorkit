# ADR-0008: Pre-release hardening (S6)

- Status: accepted
- Date: 2026-10-30

## Context

Before v0.1.0 we reviewed the backend for deployment behind a load balancer, fuzzed every parser that reads untrusted input, reviewed the frontend ([frontend-review.md](../security/frontend-review.md)), and ran SeniorKit on its own repository. This ADR records what we found and what we changed.

## Decision

### Backend

| Finding | Severity | Resolution |
|---|---|---|
| Behind any proxy, every client shared the proxy's rate-limit bucket (the TCP peer), so one busy user could lock everyone out | High | `TRUSTED_PROXIES` (IPs or CIDRs, empty by default). Only for a trusted peer is `X-Forwarded-For` read, and then only its rightmost untrusted entry; entries to its left are client-controlled. |
| Each argon2id hash holds 64 MiB and nothing bounded how many ran at once: about 20 concurrent logins could exhaust a small container's memory | High | At most 4 hashes in flight (`auth.MaxConcurrentHashes`); waiting requests give up with their request context. |
| Password sign-in and registration shared the general 120/min per-IP limit | Medium | A separate 10/min per-IP limit on those two routes (`RATE_LIMIT_AUTH_PER_MIN`). |
| The rate limiter's map could grow without bound (an IPv6 /64 holds 2^64 addresses), and above 10k clients every request swept the whole map under the lock | Medium | IPv6 clients are limited per /64. The sweep runs at most once a minute. Past 100k buckets, new clients share one overflow bucket. |
| `APP_ENV=production` accepted the localhost defaults for `PUBLIC_URL` and `FRONTEND_URL` and an empty CORS allowlist | Low | Production refuses to start without https URLs and at least one CORS origin. |
| Database connections never rotated | Low | `MaxConnLifetime` of 1 h with 5 min jitter, so failovers and credential rotation take effect. |

Already in place and re-checked: the `http.Server` read, write, header, and idle timeouts; a 1 MiB body limit; a pool limit of 20 with a 10 s `statement_timeout`; migrations as a separate job; distroless non-root images. gosec reports 0 issues. govulncheck reports 0 reachable vulnerabilities. GO-2026-5932 (the deprecated `golang.org/x/crypto/openpgp`, with no fix released) is in a module we require, but we never import the package: accepted, and re-checked weekly.

### Fuzzing

Seven targets: the managed-block merge, the `.claude/settings.json` merge, the facet-expression parser, the pack loader, the hook stdin parser, the commit-command parser, and backend report validation. Each ran 10 minutes without a crash (11 to 18 million executions each; the pack loader 23 thousand, because it compiles the schema per input). `make fuzz` runs them. (A weekly CI run of 2 minutes each was dropped later; fuzz locally before a release that changes a parser.) The seeds live in the `f.Add` calls.

Fuzzing found two merge cases:

- A file without a final newline gets one when a block is appended, because a marker must start on its own line. This is the one byte SeniorKit may add to user text; ADR-0003 now says so.
- A block body without a trailing newline, or one containing a marker, produced a file that no longer parsed. The renderer never produces such a body, but `Merge` now rejects it instead of writing it.

### Dogfooding (`seniorkit audit` on this repository)

- **Fixed: false positives in the generic secret rule.** URL values (`TokenURL: "https://…/access_token"`), paths (`apiKeys: '/api-keys'`), and HTML autocomplete tokens (`'new-password'`) were reported as hardcoded secrets. Values that are paths, URLs without credentials, or autocomplete tokens are now skipped. A URL that does carry credentials is still reported.
- **Fixed: a false positive in `typescript.dangerous-html`.** The check fired on an ESLint rule that bans `dangerouslySetInnerHTML`. It now matches only the JSX attribute or a props key, and the clean Next.js fixture carries that ESLint rule so the zero-false-positive gate covers it.
- **Fixed: a misleading score.** With no stack detected, only the cross-stack checks run, yet the report showed AI setup 100. The text report now says that only those checks ran.
- **Suppressed, with reasons in `.seniorkit/audit-ignore.yaml`:** the planted fixture secrets and the counter-examples in the vendored skills.
- **Fixed later: monorepos (OQ9).** This repository has `go.work` and `frontend/package.json` but no root manifest, so `init` detected nothing at the root, and per-module runs reported the root-level `.env.example` and `.golangci.yml` as missing. Workspace detection ([ADR-0009](0009-monorepo-workspaces.md)) fixes both: `init` at the root detects four packages and the audit scores 100.

## Consequences

- A deployment behind a proxy must set `TRUSTED_PROXIES`; `docs/deploy` says so. Setting it without a proxy in front would let clients choose their own address, so it stays empty by default.
- Logins queue under a burst instead of exhausting memory. With 4 slots and roughly 100 ms per hash, sign-in throughput tops out near 40 per second per instance, far above the per-IP limits.
- The secret rule now skips URL and path values, so a real token pasted where a URL is expected goes unreported. Provider-specific rules (AWS, GitHub, Stripe, and so on) still catch those formats.
