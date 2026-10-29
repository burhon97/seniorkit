import { describe, expect, it } from 'vitest'
import { z } from 'zod'

describe('todo validation', () => {
  it('rejects empty titles', () => {
    expect(z.object({ title: z.string().min(1) }).safeParse({ title: '' }).success).toBe(false)
  })
})
