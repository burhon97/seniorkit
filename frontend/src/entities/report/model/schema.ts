import { z } from 'zod'
import { findingSchema } from '@/entities/issue/@x/report'

const percent = z.number().int().min(0).max(100)

export const reportSummarySchema = z.object({
  id: z.uuid(),
  projectId: z.uuid(),
  score: percent,
  findings: z.number().int(),
  toolVersion: z.string(),
  generatedAt: z.string(),
  createdAt: z.string(),
})

export type ReportSummary = z.infer<typeof reportSummarySchema>

/** The stored audit report (schemas/audit-report.v1.json), as far as the dashboard reads it. */
export const auditReportSchema = z.object({
  toolVersion: z.string(),
  generatedAt: z.string(),
  packs: z.array(z.object({ id: z.string(), version: z.string() })),
  facets: z.record(z.string(), z.array(z.string())),
  score: z.object({
    overall: percent,
    categories: z.object({ security: percent, ai_setup: percent, quality: percent }),
  }),
  summary: z.object({
    critical: z.number().int(),
    high: z.number().int(),
    medium: z.number().int(),
    low: z.number().int(),
  }),
  findings: z.array(findingSchema).max(2000),
  suppressed: z.array(z.object({ checkId: z.string(), reason: z.string() })),
  checks: z.array(z.object({ id: z.string() })),
  errors: z.array(z.string()),
})

export type AuditReport = z.infer<typeof auditReportSchema>

export const reportSchema = reportSummarySchema.extend({ report: auditReportSchema })

export type Report = z.infer<typeof reportSchema>
