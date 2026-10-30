import type { components } from '@/shared/api'

type Finding = Record<string, unknown>

export const projectId = '11111111-1111-4111-8111-111111111111'
export const reportId = '22222222-2222-4222-8222-222222222222'

export function finding(i: number, over: Finding = {}): Finding {
  const sev = (['critical', 'high', 'medium', 'low'] as const)[i % 4]
  return {
    checkId: 'go.sql-injection',
    category: i % 3 === 0 ? 'quality' : 'security',
    severity: sev,
    confidence: 1,
    file: `internal/db/q${String(i)}.go`,
    line: i + 1,
    message: `SQL built with fmt.Sprintf (#${String(i)})`,
    fix: 'Use a parameterized query.',
    ...over,
  }
}

export function report(findings: Finding[], over: Partial<components['schemas']['Report']> = {}) {
  return {
    id: reportId,
    projectId,
    score: 44,
    findings: findings.length,
    toolVersion: '0.1.0',
    generatedAt: '2026-10-30T10:00:00Z',
    createdAt: '2026-10-30T10:01:00Z',
    report: {
      schemaVersion: 1,
      toolVersion: '0.1.0',
      generatedAt: '2026-10-30T10:00:00Z',
      packs: [{ id: 'go', version: '0.1.0' }],
      facets: { language: ['go'] },
      score: { overall: 44, categories: { security: 20, ai_setup: 70, quality: 66 } },
      summary: { critical: 1, high: 1, medium: 1, low: 1 },
      findings,
      suppressed: [],
      checks: [{ id: 'go.sql-injection', category: 'security', severity: 'critical', title: 'SQL injection' }],
      errors: [],
    },
    ...over,
  }
}

export const project = {
  id: projectId,
  name: 'go-api',
  createdAt: '2026-10-01T10:00:00Z',
  updatedAt: '2026-10-30T10:01:00Z',
  reportCount: 3,
  latestScore: 44,
  latestReportId: reportId,
  latestReportAt: '2026-10-30T10:01:00Z',
  recentScores: [30, 38, 44],
}
