import { describe, expect, it } from 'vitest'
import { cspMeta, securityHeaders } from './security-headers'

function parse(policy: string) {
  return Object.fromEntries(
    policy.split('; ').map((d) => {
      const [name = '', ...values] = d.split(' ')
      return [name, values]
    }),
  )
}

describe('securityHeaders', () => {
  const h = securityHeaders()
  const csp = parse(h['Content-Security-Policy'] ?? '')

  it('allows scripts, styles, and requests only to the site itself', () => {
    expect(csp['script-src']).toEqual(["'self'"])
    expect(csp['style-src']).toEqual(["'self'"])
    expect(csp['connect-src']).toEqual(["'self'"])
    expect(csp['default-src']).toEqual(["'self'"])
    expect(h['Content-Security-Policy']).not.toContain('unsafe-')
  })

  it('forbids framing, plugins, forms, and DOM XSS sinks', () => {
    expect(csp['frame-ancestors']).toEqual(["'none'"])
    expect(csp['object-src']).toEqual(["'none'"])
    expect(csp['form-action']).toEqual(["'none'"])
    expect(csp['require-trusted-types-for']).toEqual(["'script'"])
    expect(h['X-Frame-Options']).toBe('DENY')
    expect(h['X-Content-Type-Options']).toBe('nosniff')
  })
})

describe('cspMeta', () => {
  it('is the same policy without frame-ancestors, which a meta tag cannot set', () => {
    const meta = parse(cspMeta())
    expect(meta['frame-ancestors']).toBeUndefined()
    expect(meta['script-src']).toEqual(["'self'"])
    expect(meta['require-trusted-types-for']).toEqual(["'script'"])
  })
})
