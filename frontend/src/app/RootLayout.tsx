import { Navigate, Outlet, useLocation } from 'react-router'
import { useViewer } from '@/entities/user'
import { AppHeader } from '@/widgets/app-header'
import { paths } from '@/shared/routes'
import { Loading } from '@/shared/ui'

export function RootLayout() {
  return (
    <>
      <AppHeader />
      <Outlet />
    </>
  )
}

/** Signed-in routes. Others go to the login page, which sends them back afterwards. */
export function RequireAuth() {
  const viewer = useViewer()
  const location = useLocation()
  if (viewer.status === 'loading') {
    return (
      <main id="main" className="sk-page">
        <Loading />
      </main>
    )
  }
  if (viewer.status === 'anonymous') {
    return <Navigate to={paths.login} replace state={{ from: location.pathname + location.search }} />
  }
  return <Outlet />
}
