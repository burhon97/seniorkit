# Serving the dashboard

The dashboard is a static single-page app (`cd frontend && VITE_API_BASE_URL=https://<api> pnpm build` → `frontend/dist`). Any static host or CDN works, as long as it does the three things below. The hosting choice itself is still open (SPRINT_PLAN OQ5).

## 1. Send these headers on every HTML response

`frontend/security-headers.ts` is the source of truth; `vite preview` serves exactly these, and its test pins them. With `https://api.example.com` as the API:

| Header | Value |
|---|---|
| `Content-Security-Policy` | `default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; font-src 'self'; connect-src 'self' https://api.example.com; object-src 'none'; base-uri 'self'; form-action 'self'; frame-ancestors 'none'; require-trusted-types-for 'script'; trusted-types 'none'` |
| `X-Content-Type-Options` | `nosniff` |
| `X-Frame-Options` | `DENY` |
| `Referrer-Policy` | `strict-origin-when-cross-origin` |
| `Permissions-Policy` | `camera=(), microphone=(), geolocation=(), payment=()` |
| `Cross-Origin-Opener-Policy` | `same-origin` |
| `Strict-Transport-Security` | `max-age=63072000; includeSubDomains` |

The build is checked in CI (`pnpm check:dist`) so `index.html` never needs `'unsafe-inline'`.

## 2. Fall back to `index.html`

Routes such as `/dashboard` and `/reports/<id>` are client-side. Unknown paths must serve `index.html` with status 200; files under `/assets/` must not fall back.

## 3. Cache correctly

- `/assets/*` file names contain a content hash: `Cache-Control: public, max-age=31536000, immutable`.
- `index.html`: `Cache-Control: no-cache`, so a deploy takes effect on the next load.

## API settings that must match

The API's `CORS_ALLOWED_ORIGINS` and `FRONTEND_URL` must be the dashboard's exact origin (for example `https://app.example.com`). The refresh cookie is `SameSite=Strict`, so the dashboard and the API must be on the same site (for example `app.example.com` and `api.example.com`); a dashboard on a different registrable domain cannot keep a session.
