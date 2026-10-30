import { Link } from 'react-router'
import { ProjectList } from '@/widgets/project-list'
import { paths } from '@/shared/routes'

export function DashboardPage() {
  return (
    <main id="main" className="sk-page">
      <title>Projects · SeniorKit</title>
      <div className="sk-page__header">
        <h1>Projects</h1>
        <p className="sk-muted">
          Latest audit per project. Upload with <code>seniorkit audit --upload</code> (<Link to={paths.quickStart}>how</Link>).
        </p>
      </div>
      <ProjectList />
    </main>
  )
}
