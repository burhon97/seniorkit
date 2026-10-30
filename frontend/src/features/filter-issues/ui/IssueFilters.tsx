import { useId } from 'react'
import { categories, categoryLabel, severities, severityLabel } from '@/entities/issue'
import { Button } from '@/shared/ui'
import type { IssueFilters as Filters } from '../model/filters'
import './filters.css'

type Props = { filters: Filters; onChange: (patch: Partial<Filters>) => void }

export function IssueFilters({ filters, onChange }: Props) {
  const id = useId()
  const active = filters.severity ?? filters.category ?? filters.query
  return (
    <div role="search" className="sk-filters" aria-label="Filter findings">
      <div className="sk-filters__field">
        <label htmlFor={`${id}-q`}>Search</label>
        <input
          id={`${id}-q`}
          className="sk-select"
          type="search"
          placeholder="Check, message, or file"
          value={filters.query}
          maxLength={200}
          onChange={(e) => {
            onChange({ query: e.target.value })
          }}
        />
      </div>
      <div className="sk-filters__field">
        <label htmlFor={`${id}-sev`}>Severity</label>
        <select
          id={`${id}-sev`}
          className="sk-select"
          value={filters.severity ?? ''}
          onChange={(e) => {
            onChange({ severity: (e.target.value || null) as Filters['severity'] })
          }}
        >
          <option value="">All severities</option>
          {severities.map((s) => (
            <option key={s} value={s}>
              {severityLabel[s]}
            </option>
          ))}
        </select>
      </div>
      <div className="sk-filters__field">
        <label htmlFor={`${id}-cat`}>Category</label>
        <select
          id={`${id}-cat`}
          className="sk-select"
          value={filters.category ?? ''}
          onChange={(e) => {
            onChange({ category: (e.target.value || null) as Filters['category'] })
          }}
        >
          <option value="">All categories</option>
          {categories.map((c) => (
            <option key={c} value={c}>
              {categoryLabel[c]}
            </option>
          ))}
        </select>
      </div>
      {active && (
        <Button
          variant="ghost"
          onClick={() => {
            onChange({ severity: null, category: null, query: '' })
          }}
        >
          Clear filters
        </Button>
      )}
    </div>
  )
}
