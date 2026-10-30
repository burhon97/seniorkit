import { vi } from 'vitest'

export type Handler = (req: Request, params: Record<string, string>) => Response | Promise<Response>

export function json(status: number, body: unknown, headers: Record<string, string> = {}): Response {
  const type = status >= 400 ? 'application/problem+json' : 'application/json'
  return new Response(JSON.stringify(body), { status, headers: { 'Content-Type': type, ...headers } })
}

export function problem(status: number, detail?: string): Response {
  return json(status, { type: 'about:blank', title: String(status), status, ...(detail ? { detail } : {}) })
}

export const noContent = () => new Response(null, { status: 204 })

/**
 * Replaces fetch with a fake API. Routes are "METHOD /path/:param"; unmatched
 * requests get a 404 problem. Returns every request made, for assertions.
 */
export function mockApi(routes: Record<string, Handler>) {
  const calls: Request[] = []
  const table = Object.entries(routes).map(([key, handler]) => {
    const [method = '', path = ''] = key.split(' ')
    const names: string[] = []
    const re = new RegExp(
      `^${path.replace(/:([a-zA-Z]+)/g, (_, n: string) => {
        names.push(n)
        return '([^/]+)'
      })}$`,
    )
    return { method, re, names, handler }
  })
  vi.stubGlobal('fetch', async (input: RequestInfo | URL, init?: RequestInit) => {
    const req = new Request(input, init)
    calls.push(req.clone())
    const { pathname } = new URL(req.url)
    for (const r of table) {
      const m = r.re.exec(pathname)
      if (r.method === req.method && m) {
        const params = Object.fromEntries(r.names.map((n, i) => [n, decodeURIComponent(m[i + 1] ?? '')]))
        return r.handler(req, params)
      }
    }
    return problem(404)
  })
  return {
    calls,
    count: (method: string, path: string) =>
      calls.filter((c) => c.method === method && new URL(c.url).pathname === path).length,
  }
}

export const testUser = { id: '00000000-0000-4000-8000-000000000001', email: 'dev@example.test', createdAt: '2026-10-01T10:00:00Z' }

export function session(token = 'access-1') {
  return { accessToken: token, tokenType: 'Bearer' as const, expiresIn: 900, user: testUser }
}
