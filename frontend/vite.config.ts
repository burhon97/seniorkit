import { fileURLToPath, URL } from 'node:url'
import react from '@vitejs/plugin-react'
import type { Plugin } from 'vite'
import { defineConfig } from 'vitest/config'
import { cspMeta, securityHeaders } from './security-headers.ts'
import { seo } from './seo.ts'

// The site renders the repository's own Markdown docs (docs/*.md, plugin/README.md),
// imported as raw text at build time.
const repoRoot = fileURLToPath(new URL('..', import.meta.url))

/** Puts the CSP in index.html for hosts that cannot send headers (GitHub Pages). Build only. */
function cspMetaTag(): Plugin {
  return {
    name: 'seniorkit-csp-meta',
    apply: 'build',
    transformIndexHtml: () => [
      { tag: 'meta', attrs: { 'http-equiv': 'Content-Security-Policy', content: cspMeta() }, injectTo: 'head-prepend' },
    ],
  }
}

export default defineConfig({
  // GitHub Pages serves the site under /<repository name>/; BASE_PATH sets it at build time.
  base: process.env.BASE_PATH ?? '/',
  plugins: [react(), cspMetaTag(), seo()],
  resolve: {
    alias: {
      '@': fileURLToPath(new URL('./src', import.meta.url)),
      '@repo': repoRoot,
    },
  },
  server: { host: true, port: 5173, strictPort: true, fs: { allow: ['.', `${repoRoot}docs`, `${repoRoot}plugin`] } },
  preview: { port: 4173, strictPort: true, headers: securityHeaders() },
  build: { sourcemap: false },
  test: {
    environment: 'jsdom',
    globals: true,
    setupFiles: ['./src/test/setup.ts'],
    css: false,
    exclude: ['node_modules', 'dist', 'e2e'],
  },
})
