import { z } from 'zod'

const envSchema = z.object({
  VITE_API_BASE_URL: z.url(),
})

/** Parses build-time env; throws at startup with the failing keys instead of failing later at a call site. */
export function parseEnv(raw: Record<string, unknown>) {
  const result = envSchema.safeParse(raw)
  if (!result.success) {
    throw new Error(`Invalid frontend env: ${z.prettifyError(result.error)}`)
  }
  return { apiBaseUrl: result.data.VITE_API_BASE_URL.replace(/\/+$/, '') }
}

export type Env = ReturnType<typeof parseEnv>

let cached: Env | undefined

/** The app's env, parsed once. main.tsx calls it first so a bad build fails at startup. */
export function getEnv(): Env {
  cached ??= parseEnv(import.meta.env)
  return cached
}
