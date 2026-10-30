import { getEnv } from '@/shared/config'
import { Alert, buttonClass } from '@/shared/ui'

/** A full-page navigation to the API, which runs the OAuth flow (state + PKCE) and redirects back. */
export function GitHubLoginButton() {
  return (
    <a className={buttonClass('secondary', 'sk-login__github')} href={`${getEnv().apiBaseUrl}/v1/auth/github/start`}>
      Continue with GitHub
    </a>
  )
}

const messages: Record<string, string> = {
  invalid_state: 'The GitHub sign-in expired or was started in another browser. Try again.',
  github_failed: 'GitHub sign-in failed. Your GitHub account needs a verified primary email.',
  github_denied: 'GitHub sign-in was cancelled.',
  github_disabled: 'GitHub sign-in is not enabled on this server.',
  account_exists: 'An account with this email already exists. Sign in with your password.',
}

/** Explains a ?error= code from the OAuth callback. Unknown codes get a generic message, never echoed. */
export function GitHubLoginError({ code }: { code: string | null }) {
  if (!code) return null
  return <Alert tone="error">{messages[code] ?? 'Sign-in failed. Try again.'}</Alert>
}
