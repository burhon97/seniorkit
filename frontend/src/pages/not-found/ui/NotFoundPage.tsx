import { Link } from 'react-router'
import { paths } from '@/shared/routes'

export function NotFoundPage() {
  return (
    <main id="main" className="sk-page">
      <title>Page not found · SeniorKit</title>
      <meta name="robots" content="noindex" />
      <h1>Page not found</h1>
      <p>
        That address does not exist. Try the <Link to={paths.doc('quick-start')}>quick start</Link> or the{' '}
        <Link to={paths.landing}>home page</Link>.
      </p>
    </main>
  )
}
