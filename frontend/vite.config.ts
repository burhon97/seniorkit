import { fileURLToPath, URL } from 'node:url'
import react from '@vitejs/plugin-react'
import { loadEnv } from 'vite'
import { defineConfig } from 'vitest/config'
import { securityHeaders } from './security-headers.ts'

const docs = fileURLToPath(new URL('../docs', import.meta.url))

export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, process.cwd(), 'VITE_')
  return {
    plugins: [react()],
    resolve: {
      alias: {
        '@': fileURLToPath(new URL('./src', import.meta.url)),
        // User docs (e.g. quick-start.md) are imported as raw text at build time.
        '@docs': docs,
      },
    },
    server: { host: true, port: 5173, strictPort: true, fs: { allow: ['.', docs] } },
    preview: {
      port: 4173,
      strictPort: true,
      headers: env.VITE_API_BASE_URL ? securityHeaders(env.VITE_API_BASE_URL) : {},
    },
    build: { sourcemap: false },
    test: {
      environment: 'jsdom',
      globals: true,
      setupFiles: ['./src/test/setup.ts'],
      css: false,
      env: { VITE_API_BASE_URL: 'http://api.test' },
      exclude: ['node_modules', 'dist', 'e2e'],
    },
  }
})
