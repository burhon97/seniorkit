import { useMemo } from 'react'
import { categoryLabel, compareFindings, findingLocation, SeverityTag, type Finding } from '@/entities/issue'
import { CopyFixPromptButton } from '@/features/copy-fix-prompt'
import { filterFindings, IssueFilters, useIssueFilters } from '@/features/filter-issues'
import { Button, Card } from '@/shared/ui'
import './issues.css'

export const pageSize = 50

/** Findings, most severe first, filtered and paginated through the URL. */
export function IssueList({ findings }: { findings: Finding[] }) {
  const { filters, update } = useIssueFilters()
  const sorted = useMemo(() => [...findings].sort(compareFindings), [findings])
  const visible = useMemo(() => filterFindings(sorted, filters), [sorted, filters])
  const pages = Math.max(1, Math.ceil(visible.length / pageSize))
  const page = Math.min(filters.page, pages)
  const slice = visible.slice((page - 1) * pageSize, page * pageSize)

  return (
    <Card title="Issues">
      <IssueFilters filters={filters} onChange={update} />
      <p className="sk-muted" role="status">
        {visible.length === findings.length
          ? `${String(findings.length)} findings`
          : `${String(visible.length)} of ${String(findings.length)} findings match`}
      </p>
      {findings.length === 0 && <p>No issues found. Nice work.</p>}
      <ol className="sk-issues">
        {slice.map((f, i) => (
          <li key={`${f.checkId}:${f.file ?? ''}:${String(f.line ?? 0)}:${String(i)}`} className="sk-issue">
            <div className="sk-issue__head">
              <SeverityTag severity={f.severity} />
              <code className="sk-issue__check">{f.checkId}</code>
              <span className="sk-muted">{categoryLabel[f.category]}</span>
              {f.experimental && <span className="sk-muted">experimental</span>}
            </div>
            <p className="sk-issue__message">{f.message}</p>
            {f.file && <p className="sk-issue__location">{findingLocation(f)}</p>}
            <p className="sk-issue__fix">
              <span className="sk-issue__label">Fix: </span>
              {f.fix}
            </p>
            <CopyFixPromptButton finding={f} />
          </li>
        ))}
      </ol>
      {pages > 1 && (
        <nav className="sk-pager" aria-label="Findings pages">
          <Button
            variant="secondary"
            disabled={page <= 1}
            onClick={() => {
              update({ ...filters, page: page - 1 })
            }}
          >
            Previous
          </Button>
          <span aria-current="page">
            Page {page} of {pages}
          </span>
          <Button
            variant="secondary"
            disabled={page >= pages}
            onClick={() => {
              update({ ...filters, page: page + 1 })
            }}
          >
            Next
          </Button>
        </nav>
      )}
    </Card>
  )
}
