import { Link, NavLink } from 'react-router'
import { useViewer } from '@/entities/user'
import { LogoutButton } from '@/features/logout'
import { paths } from '@/shared/routes'
import { buttonClass } from '@/shared/ui'
import './header.css'

export function AppHeader() {
  const viewer = useViewer()
  return (
    <header className="sk-header">
      <a className="sk-skip-link" href="#main">
        Skip to content
      </a>
      <div className="sk-header__inner">
        <Link to={viewer.status === 'authenticated' ? paths.dashboard : paths.landing} className="sk-header__brand">
          SeniorKit
        </Link>
        <nav aria-label="Main" className="sk-header__nav">
          {viewer.status === 'authenticated' ? (
            <>
              <NavLink to={paths.dashboard}>Projects</NavLink>
              <NavLink to={paths.apiKeys}>API keys</NavLink>
              <NavLink to={paths.quickStart}>Quick start</NavLink>
            </>
          ) : (
            <NavLink to={paths.quickStart}>Quick start</NavLink>
          )}
        </nav>
        <div className="sk-header__account">
          {viewer.status === 'authenticated' && (
            <>
              <span className="sk-muted sk-header__email">{viewer.user.email}</span>
              <LogoutButton />
            </>
          )}
          {viewer.status === 'anonymous' && (
            <Link className={buttonClass('secondary')} to={paths.login}>
              Sign in
            </Link>
          )}
        </div>
      </div>
    </header>
  )
}
