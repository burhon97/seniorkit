import { z } from 'zod'

export const apiKeySchema = z.object({
  id: z.uuid(),
  name: z.string(),
  prefix: z.string(),
  createdAt: z.string(),
  lastUsedAt: z.string().optional(),
  revokedAt: z.string().optional(),
})

export type ApiKey = z.infer<typeof apiKeySchema>

export const apiKeyListSchema = z.object({ items: z.array(apiKeySchema) })

export const createdApiKeySchema = apiKeySchema.extend({ key: z.string().startsWith('sk_live_') })

export type CreatedApiKey = z.infer<typeof createdApiKeySchema>
