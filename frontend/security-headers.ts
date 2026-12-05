/**
 * The site's Content Security Policy and security headers. The site is static
 * (no API, no accounts), so it loads and connects to nothing but itself.
 *
 * `vite preview` sends every header. GitHub Pages cannot set headers, so the
 * build also puts the policy in a <meta> tag (cspMeta); a meta CSP ignores
 * frame-ancestors, so that directive is left out of it. On Pages the site can
 * therefore be framed; it has no accounts, forms, or actions, so that is
 * accepted (SECURITY.md, "Known and accepted").
 * Dev mode uses neither: the React refresh preamble is an inline script.
 */
const directives = [
  "default-src 'self'",
  "script-src 'self'",
  "style-src 'self'",
  "img-src 'self' data:",
  "font-src 'self'",
  "connect-src 'self'",
  "object-src 'none'",
  "base-uri 'self'",
  "form-action 'none'",
  "require-trusted-types-for 'script'",
  "trusted-types 'none'",
]

export function cspMeta(): string {
  return directives.join('; ')
}

export function securityHeaders(): Record<string, string> {
  return {
    'Content-Security-Policy': [...directives, "frame-ancestors 'none'"].join('; '),
    'X-Content-Type-Options': 'nosniff',
    'X-Frame-Options': 'DENY',
    'Referrer-Policy': 'strict-origin-when-cross-origin',
    'Permissions-Policy': 'camera=(), microphone=(), geolocation=(), payment=()',
    'Cross-Origin-Opener-Policy': 'same-origin',
  }
}
