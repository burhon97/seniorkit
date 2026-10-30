import { paths } from '@/shared/routes'

/** Where to go after sign-in: the page that sent us here, if it is one of ours. */
export function returnPath(state: unknown): string {
  const from = (state as { from?: unknown } | null)?.from
  return typeof from === 'string' && from.startsWith('/') && !from.startsWith('//') && from !== paths.login ? from : paths.dashboard
}
