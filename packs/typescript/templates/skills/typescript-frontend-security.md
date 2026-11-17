---
name: typescript-frontend-security
description: Prevent XSS, token leaks, open redirects, and unsafe third-party code in this TypeScript frontend. Use when rendering user content or HTML, handling auth tokens or redirects, adding env variables or third-party scripts, or reviewing frontend changes for security.
---

# Frontend security

The browser is hostile territory: anything shipped to it is public, and anything rendered from users or URLs is attacker-controlled.

## Rules

1. **XSS.** {{if has "framework" "angular"}}Let Angular escape and sanitize bindings. Never call `DomSanitizer.bypassSecurityTrust*` on untrusted data or build templates from strings; if you must render HTML, sanitize it with DOMPurify first.{{else if has "framework" "svelte"}}Let Svelte escape output (`{expression}`). Never pass untrusted data to `{@html}`; if you must render HTML, sanitize it with DOMPurify first.{{else if has "framework" "vue"}}Let Vue escape output (`{{"{{ }}"}}`). Never pass untrusted data to `v-html`; if you must render HTML, sanitize it with DOMPurify first. Never compile templates from user input.{{else}}Let React escape output. Never pass untrusted data to `dangerouslySetInnerHTML`; if you must render HTML, sanitize it with DOMPurify first.{{end}} Never build `href`/`src` from user input without allowing only `https:`/`http:`/relative URLs (blocks `javascript:`).
2. **No secrets in the bundle.** Only public values go in {{if has "framework" "next"}}`NEXT_PUBLIC_*`{{else if has "framework" "nuxt"}}`runtimeConfig.public` / `NUXT_PUBLIC_*`{{else if has "framework" "sveltekit"}}`PUBLIC_*` (`$env/static/public`){{else if has "framework" "angular"}}`environment*.ts` files or{{else}}`VITE_*` / client{{end}} env variables. API keys with privileges, signing secrets, and database URLs stay on the server.
3. **Tokens.** Prefer `HttpOnly`, `Secure`, `SameSite` cookies set by the server. Never store access or refresh tokens in `localStorage`/`sessionStorage`; never log them or put them in URLs.
4. **Authorization is the server's job.** Hiding a button is UX, not security; every action must be checked by the API.
5. **Redirects.** Validate `returnTo`/`next` parameters against an allowlist or same-origin relative paths; never redirect to an arbitrary URL.
6. **`postMessage` and storage.** Check `event.origin` on every message handler; never trust data read back from `localStorage`.
7. **Third-party code.** Load scripts only from trusted origins with Subresource Integrity where possible; review new dependencies (maintainers, install scripts, size) before adding them.
8. **Headers.** Ship a Content Security Policy without `unsafe-inline`/`unsafe-eval` scripts, plus `X-Content-Type-Options: nosniff`, `Referrer-Policy`, and `frame-ancestors`{{if has "framework" "next"}} (set them in `next.config` `headers()` or middleware){{else if has "framework" "nuxt"}} (set them in `routeRules` or with the `nuxt-security` module){{else if has "framework" "sveltekit"}} (set them in `hooks.server.ts`, and the CSP in `kit.csp`){{end}}.
9. **Forms and CSRF.** State-changing requests use non-GET methods and the server's CSRF protection or `SameSite` cookies.

## Review checklist

Search the diff for {{if has "framework" "angular"}}`bypassSecurityTrust`, `[innerHTML]`{{else if has "framework" "svelte"}}`{@html`{{else if has "framework" "vue"}}`v-html`{{else}}`dangerouslySetInnerHTML`{{end}}, `innerHTML`, `eval`, `new Function`, `window.location =`, `localStorage`, `postMessage`, `target="_blank"` without `rel="noopener"`, and new public env variables. Each hit needs a justification or a fix.
