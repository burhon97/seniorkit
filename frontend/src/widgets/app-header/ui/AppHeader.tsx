import { Link, NavLink } from 'react-router'
import { paths, repo } from '@/shared/routes'
import { GitHubIcon, MarkIcon } from '@/shared/ui'
import './header.css'

export function AppHeader() {
  return (
    <header className="sk-header">
      <a className="sk-skip-link" href="#main">
        Skip to content
      </a>
      <div className="sk-header__inner">
        <Link to={paths.landing} className="sk-header__brand">
          <MarkIcon className="sk-header__mark" />
          SeniorKit
        </Link>
        <nav aria-label="Main" className="sk-header__nav">
          <NavLink to={paths.doc('quick-start')}>Docs</NavLink>
          <NavLink to={paths.doc('ai-commands')}>Commands</NavLink>
          <NavLink to={paths.doc('commands')}>CLI reference</NavLink>
        </nav>
        <a className="sk-header__repo" href={repo.url} rel="noopener noreferrer" target="_blank">
          <GitHubIcon />
          <span>GitHub</span>
        </a>
      </div>
    </header>
  )
}
