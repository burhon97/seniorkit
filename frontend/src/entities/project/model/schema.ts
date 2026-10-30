import { z } from 'zod'

const score = z.number().int().min(0).max(100)

export const projectSchema = z.object({
  id: z.uuid(),
  name: z.string(),
  createdAt: z.string(),
  updatedAt: z.string(),
  reportCount: z.number().int(),
  latestScore: score.optional(),
  latestReportId: z.uuid().optional(),
  latestReportAt: z.string().optional(),
  recentScores: z.array(score),
})

export type Project = z.infer<typeof projectSchema>

export const projectListSchema = z.object({ items: z.array(projectSchema) })
