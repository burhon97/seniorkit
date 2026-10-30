import { Navigate, useLocation, useNavigate, useSearchParams } from 'react-router'
import { useViewer } from '@/entities/user'
import { EmailLoginForm } from '@/features/login-by-email'
import { GitHubLoginButton, GitHubLoginError } from '@/features/login-by-github'
import { Card, Loading } from '@/shared/ui'
import { returnPath } from '../model/returnPath'
import './login.css'

export function LoginPage() {
  const viewer = useViewer()
  const location = useLocation()
  const navigate = useNavigate()
  const [params] = useSearchParams()
  const next = returnPath(location.state)

  if (viewer.status === 'loading') return <Loading />
  if (viewer.status === 'authenticated') return <Navigate to={next} replace />

  return (
    <main id="main" className="sk-page sk-login">
      <title>Sign in · SeniorKit</title>
      <Card>
        <h1>Sign in to SeniorKit</h1>
        <GitHubLoginError code={params.get('error')} />
        <GitHubLoginButton />
        <p className="sk-login__or">
          <span>or</span>
        </p>
        <EmailLoginForm
          onSuccess={() => {
            void navigate(next, { replace: true })
          }}
        />
      </Card>
    </main>
  )
}
