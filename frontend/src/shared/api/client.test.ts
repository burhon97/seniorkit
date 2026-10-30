import { describe, expect, it } from 'vitest'
import { json, mockApi, problem, session } from '@/test/mockApi'
import { api } from './client'
import { getSessionState, startSession } from './session'
import { unwrap } from './errors'

describe('api client', () => {
  it('sends the in-memory access token', async () => {
    const { calls } = mockApi({ 'GET /v1/me': () => json(200, session().user) })
    startSession(session('tok-a'))
    unwrap(await api.GET('/v1/me'))
    expect(calls[0]?.headers.get('Authorization')).toBe('Bearer tok-a')
  })

  it('refreshes once for concurrent 401s and retries each request with the new token', async () => {
    let refreshes = 0
    const mock = mockApi({
      'POST /v1/auth/refresh': async () => {
        refreshes++
        await new Promise((r) => setTimeout(r, 10))
        return json(200, session('fresh'))
      },
      'GET /v1/projects': (req) =>
        req.headers.get('Authorization') === 'Bearer fresh' ? json(200, { items: [] }) : problem(401),
    })
    startSession(session('expired'))
    const results = await Promise.all(Array.from({ length: 5 }, () => api.GET('/v1/projects')))
    expect(refreshes).toBe(1)
    expect(results.map((r) => r.response.status)).toEqual([200, 200, 200, 200, 200])
    expect(mock.count('GET', '/v1/projects')).toBe(10)
  })

  it('signs out when the refresh fails, and returns the original 401', async () => {
    mockApi({
      'POST /v1/auth/refresh': () => problem(401),
      'GET /v1/projects': () => problem(401),
    })
    startSession(session('expired'))
    const r = await api.GET('/v1/projects')
    expect(r.response.status).toBe(401)
    expect(getSessionState()).toEqual({ status: 'anonymous' })
  })

  it('does not refresh on a failed login', async () => {
    const mock = mockApi({ 'POST /v1/auth/login': () => problem(401, 'invalid email or password') })
    const r = await api.POST('/v1/auth/login', { body: { email: 'a@example.test', password: 'x'.repeat(12) } })
    expect(() => unwrap(r)).toThrow('invalid email or password')
    expect(mock.count('POST', '/v1/auth/refresh')).toBe(0)
  })
})
