import { useSyncExternalStore } from 'react'
import { z } from 'zod'
import type { components } from './schema.gen'

export type User = components['schemas']['User']

export type SessionState =
  | { status: 'loading' }
  | { status: 'anonymous' }
  | { status: 'authenticated'; user: User }

const userSchema = z.object({ id: z.uuid(), email: z.string(), createdAt: z.string() })
export const sessionSchema = z.object({
  accessToken: z.string().min(1),
  tokenType: z.literal('Bearer'),
  expiresIn: z.number(),
  user: userSchema,
})
export type Session = z.infer<typeof sessionSchema>

// The access token lives only in this module's memory: never in web storage,
// where any injected script could read it. A reload gets a new one from the
// HttpOnly refresh cookie.
let accessToken: string | null = null
let state: SessionState = { status: 'loading' }
const listeners = new Set<() => void>()

function set(next: SessionState) {
  state = next
  for (const l of listeners) l()
}

export function getAccessToken(): string | null {
  return accessToken
}

export function getSessionState(): SessionState {
  return state
}

/** Stores a session returned by login, register, or refresh. */
export function startSession(session: Session): void {
  const s = sessionSchema.parse(session)
  accessToken = s.accessToken
  set({ status: 'authenticated', user: s.user })
}

export function endSession(): void {
  accessToken = null
  set({ status: 'anonymous' })
}

export function subscribeSession(listener: () => void): () => void {
  listeners.add(listener)
  return () => listeners.delete(listener)
}

export function useSession(): SessionState {
  return useSyncExternalStore(subscribeSession, getSessionState)
}

/** Test helper: back to the initial state. */
export function resetSessionForTests(): void {
  accessToken = null
  state = { status: 'loading' }
  listeners.clear()
}
