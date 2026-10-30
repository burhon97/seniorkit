import { useQuery } from '@tanstack/react-query'
import { Link } from 'react-router'
import { projectQueries } from '@/entities/project'
import { ScoreBadge } from '@/entities/report'
import { errorMessage } from '@/shared/api'
import { formatDate, formatRelative } from '@/shared/lib'
import { paths } from '@/shared/routes'
import { Alert, Button, Card, Loading, Sparkline, Table } from '@/shared/ui'

export function ProjectList() {
  const { data, error, isPending, refetch } = useQuery(projectQueries.list())

  if (isPending) return <Loading label="Loading projects…" />
  if (error) {
    return (
      <Alert tone="error" title="Could not load your projects">
        <p>{errorMessage(error)}</p>
        <Button variant="secondary" onClick={() => void refetch()}>
          Try again
        </Button>
      </Alert>
    )
  }
  if (data.length === 0) {
    return (
      <Card title="No projects yet">
        <p>Upload your first audit from a project directory:</p>
        <ol>
          <li>
            Create a key on the <Link to={paths.apiKeys}>API keys</Link> page.
          </li>
          <li>
            Run <code>seniorkit login --api-url …</code>, then <code>seniorkit audit --upload</code>.
          </li>
        </ol>
        <p className="sk-muted">
          The <Link to={paths.quickStart}>quick start</Link> has the exact commands. Uploads contain audit metadata only, never source code.
        </p>
      </Card>
    )
  }
  return (
    <Table caption="Projects" captionHidden>
      <thead>
        <tr>
          <th scope="col">Project</th>
          <th scope="col">Score</th>
          <th scope="col">Trend</th>
          <th scope="col">Reports</th>
          <th scope="col">Last audit</th>
        </tr>
      </thead>
      <tbody>
        {data.map((p) => (
          <tr key={p.id}>
            <th scope="row">{p.latestReportId ? <Link to={paths.report(p.latestReportId)}>{p.name}</Link> : p.name}</th>
            <td>
              <ScoreBadge score={p.latestScore} label={`${p.name} score`} />
            </td>
            <td>
              <Sparkline
                values={p.recentScores}
                label={p.recentScores.length > 1 ? `Last ${String(p.recentScores.length)} scores: ${p.recentScores.join(', ')}` : 'Not enough reports for a trend'}
              />
            </td>
            <td>{p.reportCount}</td>
            <td>{p.latestReportAt ? <time dateTime={p.latestReportAt} title={formatDate(p.latestReportAt)}>{formatRelative(p.latestReportAt)}</time> : '—'}</td>
          </tr>
        ))}
      </tbody>
    </Table>
  )
}
