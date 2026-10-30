import { useCallback, useMemo } from 'react'
import { useSearchParams } from 'react-router'
import { categories, severities, type Category, type Finding, type Severity } from '@/entities/issue'

export type IssueFilters = {
  severity: Severity | null
  category: Category | null
  query: string
  page: number
}

const oneOf = <T extends string>(values: readonly T[], v: string | null): T | null =>
  v !== null && (values as readonly string[]).includes(v) ? (v as T) : null

/** Filters live in the URL, so a filtered view can be shared and survives reloads. */
export function useIssueFilters() {
  const [params, setParams] = useSearchParams()
  const filters = useMemo<IssueFilters>(() => {
    const page = Number.parseInt(params.get('page') ?? '1', 10)
    return {
      severity: oneOf(severities, params.get('severity')),
      category: oneOf(categories, params.get('category')),
      query: (params.get('q') ?? '').slice(0, 200),
      page: Number.isFinite(page) && page > 0 ? page : 1,
    }
  }, [params])

  const update = useCallback(
    (patch: Partial<IssueFilters>) => {
      setParams(
        (prev) => {
          const next = new URLSearchParams(prev)
          const set = (key: string, value: string | null) => {
            if (value) next.set(key, value)
            else next.delete(key)
          }
          if ('severity' in patch) set('severity', patch.severity ?? null)
          if ('category' in patch) set('category', patch.category ?? null)
          if ('query' in patch) set('q', patch.query ?? null)
          // Changing a filter goes back to the first page.
          set('page', patch.page && patch.page > 1 ? String(patch.page) : null)
          return next
        },
        { replace: true },
      )
    },
    [setParams],
  )

  return { filters, update }
}

export function filterFindings(findings: Finding[], f: Pick<IssueFilters, 'severity' | 'category' | 'query'>): Finding[] {
  const q = f.query.trim().toLowerCase()
  return findings.filter(
    (x) =>
      (!f.severity || x.severity === f.severity) &&
      (!f.category || x.category === f.category) &&
      (!q || [x.checkId, x.message, x.file ?? ''].some((s) => s.toLowerCase().includes(q))),
  )
}
