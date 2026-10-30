import createClient from 'openapi-fetch'
import { getEnv } from '@/shared/config'
import { endSession, getAccessToken, getSessionState, startSession, sessionSchema } from './session'
import type { paths } from './schema.gen'

const authPath = /\/v1\/auth\//

function withToken(request: Request): Request {
  const token = getAccessToken()
  if (!token) return request
  const r = new Request(request)
  r.headers.set('Authorization', `Bearer ${token}`)
  return r
}

let inflight: Promise<boolean> | null = null

/**
 * Exchanges the refresh cookie for a new access token. Concurrent callers share
 * one request, and tabs take turns through a Web Lock: the server rotates the
 * cookie on every refresh and treats a second use of the old one as theft,
 * revoking the session.
 */
export function refreshSession(): Promise<boolean> {
  inflight ??= withRefreshLock(doRefresh).finally(() => {
    inflight = null
  })
  return inflight
}

function withRefreshLock(fn: () => Promise<boolean>): Promise<boolean> {
  if (typeof navigator !== 'undefined' && 'locks' in navigator) {
    return navigator.locks.request('seniorkit-refresh', fn)
  }
  return fn()
}

async function doRefresh(): Promise<boolean> {
  const res = await fetch(`${getEnv().apiBaseUrl}/v1/auth/refresh`, { method: 'POST', credentials: 'include' })
  if (!res.ok) {
    endSession()
    return false
  }
  startSession(sessionSchema.parse(await res.json()))
  return true
}

/** Resolves the session once at startup, from the refresh cookie if there is one. */
export async function ensureSession(): Promise<void> {
  if (getSessionState().status !== 'loading') return
  try {
    await refreshSession()
  } catch {
    // Unreachable API: treat as signed out; pages show their own errors.
    endSession()
  }
}

/** fetch with the access token; on a 401 it refreshes once and retries. */
async function authFetch(request: Request): Promise<Response> {
  const retry = request.clone()
  const res = await fetch(withToken(request))
  if (res.status !== 401 || authPath.test(new URL(request.url).pathname)) return res
  if (!(await refreshSession())) return res
  return fetch(withToken(retry))
}

export const api = createClient<paths>({
  baseUrl: getEnv().apiBaseUrl,
  credentials: 'include',
  fetch: authFetch,
})
