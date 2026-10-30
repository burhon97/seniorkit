# End-to-end smoke test

One Playwright test drives the production build against a real API: sign up, reload (session from the refresh cookie), create an API key, upload a report with it, open the report, filter, sign out. It fails on any CSP or Trusted Types violation.

```sh
# 1. API on :8080 with CORS for the preview origin
FRONTEND_HOST_PORT=4173 docker compose up -d postgres migrate backend
# 2. The built SPA with its production security headers on :4173
cd frontend
VITE_API_BASE_URL=http://localhost:8080 pnpm build
VITE_API_BASE_URL=http://localhost:8080 pnpm preview &
# 3. The test (uses your installed Chrome; CI installs Chromium)
E2E_API_URL=http://localhost:8080 pnpm e2e
```
