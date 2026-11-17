---
name: php-security
description: Secure this PHP project against injection, XSS, broken access control, unsafe deserialization, file and upload attacks, and leaked secrets (OWASP Top 10). Use when writing or reviewing endpoints, queries, views, uploads, authentication, or configuration.
---

# Security

Every request is hostile until validated. Defects here are findings, not suggestions.

## Rules

1. **Validate input** at the boundary{{if has "framework" "laravel"}} with FormRequests and use `$request->validated()`{{else if has "framework" "symfony"}} with Validator constraints on DTOs{{else if has "framework" "wordpress"}} with `sanitize_*()` and explicit checks{{end}}; reject unknown fields; cap lengths and sizes.
2. **Authorize every record**{{if has "framework" "laravel"}} with policies{{else if has "framework" "symfony"}} with voters{{else if has "framework" "wordpress"}} with `current_user_can()` plus a nonce{{end}}; deny by default; scope queries by owner.
3. **SQL:** bound parameters only; identifiers (columns, sort order) from an allowlist.
4. **XSS:** escape on output in its context; never print request data raw; sanitize rich text with an allowlist (HTMLPurifier{{if has "framework" "wordpress"}}, `wp_kses`{{end}}).
5. **Code and object injection:** no `eval`, `create_function`, `preg_replace` with `/e`, `extract()` on input, or `unserialize()` on outside data (use JSON; otherwise `['allowed_classes' => false]`). No `include`/`require` of paths built from input.
6. **Commands:** avoid the shell; use `Symfony\Component\Process\Process` with an argument array, or `escapeshellarg()` on every value.
7. **Files and uploads:** check type by content (`finfo`), cap size, store outside the web root under generated names; never use the client's file name; resolve read paths with `basename()` against a fixed directory.
8. **CSRF:** keep it on for every state-changing browser request; exempt only signed webhooks.
9. **Sessions and auth:** {{if has "auth" "sanctum"}}Sanctum{{else if has "auth" "passport"}}Passport{{else if has "auth" "symfony-security"}}the Symfony security bundle{{else}}the framework's authentication{{end}}, never hand-rolled; `password_hash()`/`password_verify()`; `session_regenerate_id(true)` (or the framework's equivalent) on login; cookies `Secure`, `HttpOnly`, `SameSite=Lax`.
10. **Secrets** from the environment only{{if has "framework" "symfony"}} (`.env.local` or real env vars, never committed){{else}} (`.env` is never committed){{end}}; compare them with `hash_equals()`; generate tokens with `random_bytes()`.
11. **Outbound requests** keep TLS verification on and have timeouts; URLs from users go through a host allowlist (SSRF).
12. **Errors and headers:** debug off in production, generic error pages; send security headers (CSP, `X-Content-Type-Options`, `Referrer-Policy`) and a strict CORS allowlist.
13. **Dependencies:** run `composer audit` before adding or upgrading packages, and commit composer.lock.

## Review checklist

Trace each new input to its sinks (SQL, shell, file path, include, HTML, redirect, log). Search the diff for `$_GET`, `$_POST`, `$_REQUEST`, `->all()`, `Raw(`, `{!!`, `|raw`, `unserialize`, `eval`, `exec(`, `shell_exec`, `file_get_contents($`, `getClientOriginalName`, `==` on tokens, and `verify => false`.
