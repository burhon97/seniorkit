---
name: kotlin-security
description: Secure this Kotlin service against injection, broken access control, unsafe deserialization, SSRF, weak crypto, and leaked secrets (OWASP Top 10). Use when writing or reviewing endpoints, queries, authentication, file or network access, or configuration.
---

# Security

Every request is hostile until validated. Defects here are findings, not suggestions.

## Rules

1. **Validate input** at the boundary with the RequestValidation plugin or explicit checks; reject unknown fields; cap body sizes and string lengths.
2. **Authenticate and authorize per record.** `authenticate { }` around protected routes; ownership checks in services. Return 404 for records the caller may not see.
3. **Injection:** bound parameters only (no `$` in SQL, JPQL, or LDAP filters); `ProcessBuilder` with an argument list, never a shell string.
4. **Deserialization:** explicit DTO types with kotlinx.serialization or Jackson; never `ObjectInputStream` or Jackson default typing on outside data; XML parsers with DTDs disabled.
5. **Tokens and passwords:** Ktor's `jwt` or `session` providers, never hand-rolled; verify JWT signature, `exp`, `iss`, and `aud` with a pinned algorithm; hash passwords with BCrypt or Argon2.
6. **Sessions and CSRF:** cookies `Secure`, `HttpOnly`, `SameSite`; keep CSRF protection on for cookie-based auth.
7. **Secrets** come from the environment or a secret store, are validated at startup, and are never logged or returned.
8. **Crypto:** SecureRandom, AES-GCM with a random IV, SHA-256+; never MD5, SHA-1, DES, or ECB.
9. **Files:** generated names for uploads, `normalize()` plus a base-directory check for reads, type checked by content, size capped.
10. **SSRF:** outbound requests to user-supplied URLs go through a host allowlist and block private, loopback, and metadata addresses; TLS verification stays on.
11. **Responses and errors:** only the fields needed; generic error bodies; security headers and a strict CORS allowlist.
12. **Abuse:** rate-limit authentication and expensive endpoints (the `RateLimit` plugin).

## Review checklist

Trace each new input to its sinks (query, command, file path, URL, deserializer, log). Search the diff for `"$`, `+ "` in SQL, `exec(`, `ObjectInputStream`, `permitAll`, `csrf`, `checkServerTrusted`, `MessageDigest`, `Cipher.getInstance`, `Random`, and `originalFilename`.
