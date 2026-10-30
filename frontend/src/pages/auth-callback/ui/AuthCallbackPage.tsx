import { Link, Navigate } from 'react-router'
import { useViewer } from '@/entities/user'
import { paths } from '@/shared/routes'
import { Alert, Loading } from '@/shared/ui'

/** GitHub sign-in lands here with the refresh cookie set; the app exchanges it for a session at startup. */
export function AuthCallbackPage() {
  const viewer = useViewer()
  if (viewer.status === 'authenticated') return <Navigate to={paths.dashboard} replace />
  return (
    <main id="main" className="sk-page">
      <title>Signing in · SeniorKit</title>
      {viewer.status === 'loading' ? (
        <Loading label="Signing you in…" />
      ) : (
        <Alert tone="error" title="Sign-in did not complete">
          <p>
            Your browser may be blocking cookies for the API. <Link to={paths.login}>Try again</Link>.
          </p>
        </Alert>
      )}
    </main>
  )
}
