---
name: swift-security
description: Secure this Swift server against injection, broken access control, path traversal, SSRF, weak crypto, and leaked secrets (OWASP Top 10). Use when writing or reviewing routes, queries, authentication, file or network access, or configuration.
---

# Security

Every request is hostile until validated. Defects here are findings, not suggestions.

## Rules

1. **Validate input** before decoding{{if has "framework" "vapor"}} (`Validatable` with `validations.add("title", as: String.self, is: !.empty && .count(...200))`){{end}}; reject unknown fields; cap body sizes.
2. **Authenticate and authorize per record:** authenticated route groups with a guard middleware, then an ownership check in the query; deny by default.
3. **Injection:** query builder or `\(bind:)` only, never `\(value)` or `\(unsafeRaw:)` in SQL; `Process` with an argument array, never `sh -c` with interpolation.
4. **Files:** generated names for uploads; never build a path from request input; serve only from `Public/` through the file middleware.
5. **Tokens and passwords:** {{if has "auth" "jwt"}}JWTKit with a pinned algorithm and `exp`/`iss`/`aud` checks{{else}}a maintained JWT or session library{{end}}; hash passwords with Bcrypt (`Bcrypt.hash`); compare secrets in constant time.
6. **Sessions and cookies:** `Secure`, `HttpOnly`, `SameSite`; CSRF protection for cookie-based form posts.
7. **Secrets** from `Environment.get` or a secret store, checked at startup, never logged or returned.
8. **Crypto:** swift-crypto (`SHA256`, `AES.GCM`, `ChaChaPoly`); never MD5, SHA-1, or ECB.
9. **SSRF:** outbound requests to user-supplied URLs go through a host allowlist and block private, loopback, and metadata addresses; TLS verification stays on.
10. **Responses and errors:** only the fields needed; generic error bodies; security headers and a strict CORS allowlist (never `.all` with credentials).
11. **Abuse:** rate-limit sign-in and expensive routes.

## Review checklist

Trace each new input to its sinks (query, command, file path, URL, log). Search the diff for `\(` inside SQL strings, `unsafeRaw`, `"-c"`, `streamFile`, `.redirect(to:`, `allowedOrigin: .all`, `Insecure.`, and `print(`.
