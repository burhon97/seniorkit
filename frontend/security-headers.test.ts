import { describe, expect, it } from 'vitest'
import { securityHeaders } from './security-headers'

describe('securityHeaders', () => {
  const h = securityHeaders('https://api.example.test/base/')
  const csp = Object.fromEntries(
    (h['Content-Security-Policy'] ?? '').split('; ').map((d) => {
      const [name = '', ...values] = d.split(' ')
      return [name, values]
    }),
  )

  it('allows scripts and styles only from the app origin', () => {
    expect(csp['script-src']).toEqual(["'self'"])
    expect(csp['style-src']).toEqual(["'self'"])
    expect(h['Content-Security-Policy']).not.toContain('unsafe-')
  })

  it('lets the app call the API origin and nothing else', () => {
    expect(csp['connect-src']).toEqual(["'self'", 'https://api.example.test'])
    expect(csp['default-src']).toEqual(["'self'"])
  })

  it('forbids framing, plugins, and DOM XSS sinks', () => {
    expect(csp['frame-ancestors']).toEqual(["'none'"])
    expect(csp['object-src']).toEqual(["'none'"])
    expect(csp['require-trusted-types-for']).toEqual(["'script'"])
    expect(h['X-Frame-Options']).toBe('DENY')
    expect(h['X-Content-Type-Options']).toBe('nosniff')
  })
})
