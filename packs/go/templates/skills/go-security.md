---
name: go-security
description: Secure this Go service against injection, broken authorization, SSRF, path traversal, weak crypto, and secret leaks, and run gosec and govulncheck. Use when writing or reviewing handlers, auth, SQL, file or network access, crypto, or configuration.
---

# Security

Every handler is a public entry point and every input is hostile until validated.

## Rules

1. **Validate input** (body, path, query, headers) with size limits (`http.MaxBytesReader`), `DisallowUnknownFields`, and explicit field checks.
2. **Authorize per resource.** Middleware authenticates; the handler or service checks that the caller may act on *this* record. Scope queries by owner (`WHERE id = $1 AND user_id = $2`).
3. **SQL** uses placeholders{{if has "db_access" "sqlc"}} or sqlc-generated queries{{end}}{{if has "db_access" "gorm"}}; with GORM never pass input to `Raw`, `Exec`, `Order`, or string `Where` clauses{{end}}. Never build SQL with `fmt.Sprintf` or `+`.
4. **Commands:** `exec.CommandContext(ctx, "bin", args...)` with an argument list; never `sh -c` with input.
5. **Paths:** resolve user-supplied paths with `filepath.Clean` and ensure they stay under the base directory, or use `os.Root` (Go 1.24+).
6. **SSRF:** outbound requests to user-supplied URLs go through a host allowlist and a dialer that blocks private, loopback, and link-local addresses.
7. **Crypto:** `crypto/rand` for tokens and ids, never `math/rand`; passwords with `bcrypt` or `argon2id`; `subtle.ConstantTimeCompare` for secrets; TLS 1.2+ with verification on.
8. **JWT:**{{if has "auth" "jwt"}} with `golang-jwt/jwt/v5`, pin the signing method (`jwt.WithValidMethods`) and validate `exp`, `iss`, `aud`.{{else}} if used, pin the signing method and validate `exp`, `iss`, `aud`.{{end}}
9. **Secrets** come from env or a secret manager, are validated at startup, and are never logged or returned.
10. **HTTP server:** timeouts set, security headers on responses, strict CORS allowlist, rate limits on auth and expensive endpoints.
11. **Errors** to clients are generic; details go to logs without personal data.

## Tools

```sh
govulncheck ./...
gosec ./...
go test -race ./...
```
Fix reachable vulnerabilities by upgrading the module; document any accepted `gosec` finding with `#nosec G<id> -- reason`.
