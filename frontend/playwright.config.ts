import { defineConfig } from '@playwright/test'

// Smoke test against a running stack: the built SPA served with its security
// headers (vite preview) and the API from docker compose. See e2e/README.md.
export default defineConfig({
  testDir: 'e2e',
  timeout: 30_000,
  retries: process.env.CI ? 1 : 0,
  reporter: process.env.CI ? [['github'], ['list']] : 'list',
  use: {
    baseURL: process.env.E2E_BASE_URL ?? 'http://localhost:4173',
    // Locally, use the installed Chrome instead of downloading a browser.
    ...(process.env.CI ? {} : { channel: 'chrome' }),
    trace: 'retain-on-failure',
  },
})
