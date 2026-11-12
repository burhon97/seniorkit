---
name: typescript-backend-security
description: Secure this TypeScript backend against injection, broken authentication and authorization, SSRF, secret leaks, and abuse (OWASP Top 10). Use when writing or reviewing endpoints, auth, queries, file or network access, webhooks, or configuration.
---

# Backend security

Every endpoint is public and every input is hostile until validated. Defects found here are findings, not suggestions.

## Rules

1. **Validate all input** (body, params, query, headers, cookies) with a schema{{if has "validation" "zod"}} (Zod `safeParse`){{else if has "validation" "valibot"}} (Valibot){{end}} at the boundary; reject unknown fields; cap sizes and lengths.
2. **Authenticate, then authorize per resource.** Check that the caller owns or may act on *this* record, not only that they are signed in; scope queries by owner. Deny by default.
3. **Injection.** Parameterized queries or the ORM's query builder only; never interpolate input into SQL{{if has "orm" "prisma"}} (`$queryRawUnsafe` is forbidden; use `$queryRaw` tagged templates){{end}}, shell commands, or file paths. Use `execFile` with an argument array, never `exec` with a string.
4. **Mass assignment.** Pick allowed fields from the parsed input; never spread a request body into a create/update.
5. **Secrets** come from env, are validated at startup, and are never logged, returned, or committed. New variables go in `.env.example`.
6. **Passwords and tokens.** Hash passwords with argon2id or bcrypt; compare secrets with `crypto.timingSafeEqual`; sign JWTs with a pinned algorithm and verify `exp`, `iss`, `aud`; short-lived access tokens.
7. **SSRF.** Server-side fetches of user-supplied URLs go through an allowlist of hosts and block private, loopback, and metadata IP ranges.
8. **Files.** Check type by content, cap size, store outside the web root with generated names; never use the client filename in a path.
9. **Webhooks** verify the provider's signature on the raw body and reject old timestamps.
10. **Abuse.** Rate limit auth, password reset, and expensive endpoints; lock out or slow repeated failures.
11. **Responses and errors** return only needed fields and generic error messages; set security headers and a strict CORS allowlist (never `*` with credentials).
12. **Dependencies.** Run the dependency audit before adding or upgrading packages.

## Review checklist

Trace each new input to its sinks (query, command, path, URL, HTML, log). For each new endpoint answer: who may call it, what do they own, what is returned, what is logged.
