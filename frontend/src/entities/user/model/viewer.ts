import { useSession, type SessionState } from '@/shared/api'

/** The signed-in user, or why there is none yet. */
export function useViewer(): SessionState {
  return useSession()
}
