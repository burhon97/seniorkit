import { Link } from 'react-router'
import { paths, repo } from '@/shared/routes'
import { MarkIcon } from '@/shared/ui'
import './footer.css'

export function AppFooter() {
  return (
    <footer className="sk-footer">
      <div className="sk-footer__inner">
        <p className="sk-footer__brand">
          <MarkIcon className="sk-footer__mark" />
          SeniorKit. Free and open source under the{' '}
          <a href={repo.file('LICENSE')} rel="noopener noreferrer" target="_blank">
            Apache 2.0 license
          </a>
          .
        </p>
        <nav aria-label="Footer" className="sk-footer__nav">
          <Link to={paths.doc('quick-start')}>Quick start</Link>
          <a href={repo.file('CONTRIBUTING.md')} rel="noopener noreferrer" target="_blank">
            Contributing
          </a>
          <a href={repo.file('SECURITY.md')} rel="noopener noreferrer" target="_blank">
            Security
          </a>
          <a href={repo.url} rel="noopener noreferrer" target="_blank">
            GitHub
          </a>
        </nav>
      </div>
    </footer>
  )
}
