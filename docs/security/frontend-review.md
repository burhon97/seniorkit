# Frontend security review (S6-T7)

- Date: 2026-10-30
- Scope: `frontend/` at the end of Sprint 5, against the OWASP risks for single-page apps.
- Result: no high findings. One low finding fixed, two accepted with reasons.

## What was checked

| Area | Result |
|---|---|
| **XSS sinks** | No `dangerouslySetInnerHTML`, `innerHTML`, `outerHTML`, `eval`, or `new Function` anywhere in `src/`. ESLint bans all of them (verified by planting each one). Report text renders as React text; a test shows `<img onerror>` in a finding stays text. |
| **Markdown** | The quick-start renderer builds React elements from a safe subset. Links allow only `http(s)`, same-origin paths, and fragments (`isSafeHref`); external links get `rel="noopener noreferrer"`. |
| **CSP** | `default-src 'self'`, no `unsafe-inline` or `unsafe-eval`, `require-trusted-types-for 'script'`, `frame-ancestors 'none'`. The Playwright smoke test fails on any CSP or Trusted Types violation in a real browser, and found none. |
| **Tokens** | The access token is held in module memory only. The refresh token is an `HttpOnly; Secure; SameSite=Strict` cookie scoped to `/v1/auth`. ESLint bans `localStorage`, `sessionStorage`, and `indexedDB`, and the e2e test asserts web storage is empty after sign-in. |
| **CSRF** | The only cookie-authenticated endpoints (`/v1/auth/refresh`, `/logout`) are POST with `SameSite=Strict`, and the API's CORS allowlist names exact origins. Everything else needs the bearer token, which a cross-site page cannot read. |
| **Open redirects** | The return path after sign-in comes from router state that only `RequireAuth` sets. GitHub sign-in errors map known codes to fixed messages and never echo the query. |
| **API key handling** | A new key is shown once, then dropped from the mutation and query caches when the dialog closes (tested). |
| **Error disclosure** | Error boundaries show a generic message; details go to the console only. API problem details from the backend are generic by design. |
| **Dependencies** | `pnpm audit --audit-level=high`: no known vulnerabilities. Runtime dependencies are React, React Router, TanStack Query, Zod, and openapi-fetch. |
| **Build output** | No source maps in production. `check:dist` fails the build on any inline script, inline style, or inline event handler, which the CSP would block anyway. |

## Findings

| # | Finding | Severity | Status |
|---|---|---|---|
| F1 | `returnPath` accepted `/\evil.example` and paths containing tabs or newlines. Browsers read `/\` like `//` and drop tabs and newlines, so such a path can resolve to another host. Not reachable today, because the value comes from router state rather than the URL. | Low | Fixed: only a single leading `/` followed by no backslash or whitespace is accepted, with test cases for both tricks. |
| F2 | "Copy fix prompt" puts report text (check messages and fixes) into a prompt for Claude Code. A crafted report could carry instructions. | Low | Accepted: a user sees only reports uploaded with their own API key, so the only possible author of such text is the user. The schema caps messages at 300 and fixes at 400 characters. |
| F3 | The top-level error boundary logs errors to the console in production. | Info | Accepted: the console is local to the user, and no tokens are in the error objects. |

## Re-running this review

`pnpm lint` (the XSS and storage bans), `pnpm test` (injection, cache, and redirect tests), `pnpm e2e` (CSP, Trusted Types, and storage in a real browser), and `pnpm audit`. CI runs all of them except `pnpm audit`, which the security workflow runs.
