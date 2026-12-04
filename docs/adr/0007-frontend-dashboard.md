# ADR-0007: Frontend dashboard: FSD slices, in-memory tokens, no UI library

- Status: superseded by ADR-0034
- Date: 2026-10-30

## Context

The dashboard shows uploaded audit metadata and manages the CLI keys that can write to an account.
An XSS bug there could steal a session or create keys, so the defaults must make that hard. The
team is small, so the frontend should stay small and need few dependencies.

## Decision

- **Layers:** strict Feature-Sliced Design (`app → pages → widgets → features → entities → shared`).
  ESLint boundaries enforces layer direction and steiger enforces public APIs. Steiger's
  `insignificant-slice` rule stays off: the slice map in SPRINT_PLAN §4 is deliberate, and most
  MVP slices have one consumer.
- **API client:** `openapi-typescript` generates types from `backend/api/openapi.yaml` (`pnpm
  gen:api`; CI fails on drift), and `openapi-fetch` calls the API. Every response is parsed with
  Zod in its entity (`entities/*/model`), so a malformed response is an error state, not bad data.
- **Tokens:** the access token lives only in module memory (`shared/api/session.ts`). A reload
  exchanges the HttpOnly refresh cookie for a new one. On a 401 the client refreshes once and
  retries. Concurrent refreshes share one request, and tabs serialize through a Web Lock, because
  the server treats a second use of a rotated refresh token as theft and revokes the session.
  ESLint bans `localStorage`, `sessionStorage`, `indexedDB`, `dangerouslySetInnerHTML`, and
  `innerHTML` everywhere in `src/`.
- **UI kit (OQ10):** hand-written components on CSS design tokens with light and dark themes. The
  dialog uses the native `<dialog>` element, not Radix: Radix's scroll lock injects `<style>`
  elements, which the CSP (`style-src 'self'`) blocks. We test focus, Tab trapping, Escape, and
  focus return ourselves, and run axe on every component and page.
- **Plaintext API keys** stay only in the create dialog's mutation state (`gcTime: 0`, reset on
  close). The key list is refetched, never written from the create response.
- **Docs in the app:** the quick-start page bundles `docs/quick-start.md` at build time through a
  tiny Markdown subset renderer that outputs React elements only. HTML in the source renders as
  text, and only http(s), same-site, and fragment links are allowed.
- **Data on the dashboard:** `GET /v1/projects` returns each project's last 5 scores and latest
  report id, so the trend column needs one request, not one per project.
- **Headers (OQ5, partial):** `frontend/security-headers.ts` defines the CSP and other headers.
  `vite preview` applies them, and `docs/deploy/frontend-headers.md` lists what any host must
  set. The host itself is still open.

## Consequences

- No component library means more code of our own to maintain, but it is about 400 lines, the
  initial load is about 140 KB gzipped (budget 200 KB, checked in CI), and nothing injects styles
  or scripts.
- GitHub sign-in always lands on the dashboard. Remembering the original page across the OAuth
  round trip would need web storage or a server-side `next` parameter; we chose neither for now.
- If a component library is adopted later, it must work under `style-src 'self'` and Trusted
  Types.
