import { describe, expect, it } from 'vitest'

describe('POST /api/users', () => {
  it('rejects invalid input', async () => {
    const { POST } = await import('../app/api/users/route')
    const res = await POST(new Request('http://x', { method: 'POST', body: '{}' }))
    expect(res.status).toBe(400)
  })
})
