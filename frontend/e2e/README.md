# End-to-end tests

Playwright drives the production build of the docs site, served with its security headers by `vite preview`. The smoke test goes from the landing page to the docs and between them, opens a deep link to a heading, and fails on any CSP or Trusted Types violation. The a11y test runs axe on key pages in light and dark themes.

```sh
cd frontend
pnpm build
pnpm preview &
pnpm e2e   # uses your installed Chrome; CI installs Chromium
```
