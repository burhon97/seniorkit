import { z } from 'zod'

export const severities = ['critical', 'high', 'medium', 'low'] as const
export type Severity = (typeof severities)[number]

export const categories = ['security', 'ai_setup', 'quality'] as const
export type Category = (typeof categories)[number]

export const categoryLabel: Record<Category, string> = {
  security: 'Security',
  ai_setup: 'AI setup',
  quality: 'Quality',
}

export const severityLabel: Record<Severity, string> = {
  critical: 'Critical',
  high: 'High',
  medium: 'Medium',
  low: 'Low',
}

/** One audit finding (schemas/audit-report.v1.json). Unknown fields are ignored, not trusted. */
export const findingSchema = z.object({
  checkId: z.string().max(80),
  category: z.enum(categories),
  severity: z.enum(severities),
  confidence: z.number(),
  file: z.string().max(512).optional(),
  line: z.number().int().min(1).optional(),
  message: z.string().max(300),
  fix: z.string().max(400),
  experimental: z.boolean().optional(),
})

export type Finding = z.infer<typeof findingSchema>

const rank: Record<Severity, number> = { critical: 0, high: 1, medium: 2, low: 3 }

/** Most severe first, then by file and line, so the list order is stable. */
export function compareFindings(a: Finding, b: Finding): number {
  return (
    rank[a.severity] - rank[b.severity] ||
    (a.file ?? '').localeCompare(b.file ?? '') ||
    (a.line ?? 0) - (b.line ?? 0) ||
    a.checkId.localeCompare(b.checkId)
  )
}

export function findingLocation(f: Pick<Finding, 'file' | 'line'>): string {
  if (!f.file) return ''
  return f.line ? `${f.file}:${String(f.line)}` : f.file
}
