import { Link } from 'react-router'
import { paths } from '@/shared/routes'

export function NotFoundPage() {
  return (
    <main id="main" className="sk-page">
      <title>Page not found · SeniorKit</title>
      <h1>Page not found</h1>
      <p>
        That address does not exist. <Link to={paths.landing}>Go to the home page</Link>.
      </p>
    </main>
  )
}
