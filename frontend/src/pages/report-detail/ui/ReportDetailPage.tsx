import { useQuery } from '@tanstack/react-query'
import { Link, useParams } from 'react-router'
import { reportQueries } from '@/entities/report'
import { IssueList } from '@/widgets/issue-list'
import { ReportSummary } from '@/widgets/report-summary'
import { errorMessage, isApiError } from '@/shared/api'
import { formatDate } from '@/shared/lib'
import { paths } from '@/shared/routes'
import { Alert, Button, Loading } from '@/shared/ui'

const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i

function NotFound() {
  return (
    <Alert tone="error" title="Report not found">
      <p>
        It may belong to another account or have been removed. <Link to={paths.dashboard}>Back to projects</Link>
      </p>
    </Alert>
  )
}

export function ReportDetailPage() {
  const { reportId = '' } = useParams()
  const valid = uuid.test(reportId)
  const { data, error, isPending, refetch } = useQuery({ ...reportQueries.detail(reportId), enabled: valid })

  let body
  if (!valid || isApiError(error, 404)) body = <NotFound />
  else if (error) {
    body = (
      <Alert tone="error" title="Could not load this report">
        <p>{errorMessage(error)}</p>
        <Button variant="secondary" onClick={() => void refetch()}>
          Try again
        </Button>
      </Alert>
    )
  } else if (isPending) body = <Loading label="Loading report…" />
  else {
    body = (
      <div className="sk-stack">
        <ReportSummary report={data} />
        <IssueList findings={data.report.findings} />
      </div>
    )
  }

  return (
    <main id="main" className="sk-page">
      <title>Audit report · SeniorKit</title>
      <div className="sk-page__header">
        <h1>Audit report</h1>
        {data && <p className="sk-muted">Uploaded {formatDate(data.createdAt)}</p>}
      </div>
      <p>
        <Link to={paths.dashboard}>← All projects</Link>
      </p>
      {body}
    </main>
  )
}
