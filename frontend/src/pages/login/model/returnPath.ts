import { paths } from '@/shared/routes'

// A same-origin path. Browsers read "/\" like "//" and drop tabs and newlines,
// so both could turn a path into another host.
const LOCAL_PATH = /^\/(?![/\\])[^\\\s]*$/

/** Where to go after sign-in: the page that sent us here, if it is one of ours. */
export function returnPath(state: unknown): string {
  const from = (state as { from?: unknown } | null)?.from
  return typeof from === 'string' && LOCAL_PATH.test(from) && from !== paths.login ? from : paths.dashboard
}
