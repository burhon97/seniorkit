import { categoryLabel, severities, severityLabel, categories } from '@/entities/issue'
import { ScoreBadge, type Report } from '@/entities/report'
import { formatDate } from '@/shared/lib'
import { Alert, Card } from '@/shared/ui'
import './summary.css'

export function ReportSummary({ report }: { report: Report }) {
  const r = report.report
  return (
    <div className="sk-summary">
      <Card title="Score">
        <div className="sk-summary__scores">
          <div className="sk-summary__overall">
            <ScoreBadge score={r.score.overall} size="lg" label="Overall score" />
            <span className="sk-muted">overall</span>
          </div>
          <dl className="sk-summary__categories">
            {categories.map((c) => (
              <div key={c}>
                <dt>{categoryLabel[c]}</dt>
                <dd>
                  <ScoreBadge score={r.score.categories[c]} label={`${categoryLabel[c]} score`} />
                </dd>
              </div>
            ))}
          </dl>
        </div>
      </Card>
      <Card title="Findings">
        <dl className="sk-summary__counts">
          {severities.map((s) => (
            <div key={s} className={`sk-summary__count sk-summary__count--${s}`}>
              <dt>{severityLabel[s]}</dt>
              <dd>{r.summary[s]}</dd>
            </div>
          ))}
        </dl>
        <p className="sk-muted sk-summary__meta">
          {r.checks.length} checks ran · {r.suppressed.length} suppressed · audited <time dateTime={report.generatedAt}>{formatDate(report.generatedAt)}</time> with seniorkit {report.toolVersion}
        </p>
        {r.errors.length > 0 && (
          <Alert tone="info" title={`${String(r.errors.length)} checks could not run`}>
            <p>Their results are unknown, not clean.</p>
          </Alert>
        )}
      </Card>
    </div>
  )
}
