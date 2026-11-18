---
name: dart-server-security
description: Secure this Dart server against injection, broken access control, path traversal, SSRF, and leaked secrets (OWASP Top 10). Use when writing or reviewing routes, middleware, queries, authentication, file or network access, or configuration.
---

# Server security

Every request is hostile until validated. Defects here are findings, not suggestions.

## Rules

1. **Validate input** (body, path, query, headers) into typed models; reject unknown fields and wrong types; cap body sizes and string lengths.
2. **Authenticate in middleware, authorize per record** in the handler or service; deny by default.
3. **Injection:** parameterized queries only (`?` or named parameters in the driver); `Process.run` with an argument list and no shell.
4. **Files:** never build paths from request input; serve static files only from a fixed directory; check `p.isWithin(base, path)` after `p.normalize`.
5. **Tokens and passwords:** a maintained JWT package with a pinned algorithm and `exp`/`iss`/`aud` checks; passwords hashed with a slow hash (bcrypt or argon2) on the server; constant-time comparison for secrets.
6. **Secrets** from `Platform.environment`, checked at startup, never logged or returned.
7. **SSRF:** outbound requests to user-supplied URLs go through a host allowlist and block private and metadata addresses; TLS verification stays on.
8. **Responses and errors:** only the needed fields; generic error bodies; security headers; a strict CORS allowlist.
9. **Abuse:** rate-limit sign-in and expensive routes.

## Review checklist

Trace each new input to its sinks (query, command, file path, URL, log). Search the diff for `$` in SQL strings, `Process.run('sh'`, `File(`, `Access-Control-Allow-Origin`, `badCertificateCallback`, and `print(`.
