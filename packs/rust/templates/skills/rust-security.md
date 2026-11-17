---
name: rust-security
description: Secure this Rust code against injection, broken authentication and authorization, weak crypto, disabled TLS checks, path traversal and zip slip, denial of service, leaked secrets and error details, unsafe misuse, and vulnerable crates. Use when writing or reviewing code that handles input, auth, files, processes, HTTP, crypto, unsafe, or dependencies.
---

# Security

Memory safety does not stop logic bugs: every value from a request, a file, a message, or the environment is attacker-controlled until validated.

## Rules

1. **SQL:** bind every value ({{if has "db_access" "sqlx"}}`.bind()` or `query!`{{else if has "db_access" "diesel"}}the Diesel query builder{{else}}placeholders and parameters{{end}}); never `format!` a query. Identifiers (sort column, table) come from a `match` allowlist.
2. **Commands:** `Command::new(program).arg(value)` passes arguments without a shell; never `sh -c` or `cmd /C` with input. Check arguments against an allowlist and put `--` before user values so they cannot become options.
3. **Authentication:**{{if has "auth" "jwt"}} `jsonwebtoken` with an explicit algorithm in `Validation::new(Algorithm::HS256)` (or RS256/EdDSA), `set_issuer`, `set_audience`, `exp` required; never `insecure_disable_signature_validation`.{{end}} Passwords hashed with Argon2id ({{if has "password_hash" "argon2"}}`argon2`/`password-auth`{{else}}`argon2` crate{{end}}) and a random salt; compare tokens and MACs with `subtle::ConstantTimeEq`; short session lifetimes, refresh tokens stored hashed.
4. **Authorization:** deny by default (auth middleware on the router, public routes listed explicitly); ownership checked in the service for every read and write by id; 404 for other users' resources when existence is private.
5. **Input and DoS:** body size limits, request timeouts, rate limits on login and expensive endpoints, capped pagination, bounded collections from input, and `#[serde(deny_unknown_fields)]`. The `regex` crate is linear-time, but cap input length anyway; limit recursion depth in parsers (`serde_json` is limited by default; check other formats).
6. **Files:** resolve user paths with `canonicalize` and require `starts_with(base)`; uploads get a generated name; archives through `enclosed_name()` (zip) or `unpack_in` (tar). Create temporary files with `tempfile`.
7. **Crypto:** use `ring`, RustCrypto AEADs (`aes-gcm`, `chacha20poly1305`), or `rustls`; never DES, RC4, ECB, MD5, or SHA-1 for security, and never your own construction. Random values for keys and tokens from `OsRng`/`getrandom`; never `SmallRng`, `fastrand`, or a fixed seed.
8. **TLS:** `rustls` or native-tls with verification on; never `danger_accept_invalid_certs(true)` or a verifier that accepts everything. For a private CA, add the CA certificate.
9. **Secrets:** from the environment or a secret manager at startup; hold them in `secrecy::SecretString`; never in code, `Cargo.toml`, committed config, `Debug` output, or logs.
10. **Errors to clients** are generic; the cause goes to the logs. No `e.to_string()` in 500 bodies.
11. **Web:** CORS only for configured origins, cookies `Secure` + `HttpOnly` + `SameSite`, CSRF protection for cookie-authenticated forms, templates escape output (no `|safe` or `PreEscaped` on user content), redirects only to checked relative paths.
12. **unsafe and FFI** are part of the attack surface: every block needs a SAFETY argument; fuzz parsers of untrusted input with `cargo fuzz`.
13. **Integer handling:** `checked_*` arithmetic and `try_from` for sizes and offsets from input; release builds wrap on overflow silently.

## Dependencies

{{if has "audit" "cargo-deny"}}`cargo deny check` (advisories, licenses, bans, sources) runs on every dependency change.{{else}}Run `cargo audit` (or `cargo deny check advisories`) in CI and after every `Cargo.lock` change.{{end}} Keep `Cargo.lock` committed for binaries; prefer widely used, maintained crates; review `build.rs` and proc-macro crates before adding them, since they run code at build time. Check `cargo tree -d` for duplicate versions.

## Review

For each input: where is it parsed into a validated type, who may send it, and what happens with an empty, huge, deeply nested, or hostile value? Run `cargo clippy -- -D warnings` (with `clippy::unwrap_used` and `clippy::indexing_slicing` on request paths) and treat each warning as a bug until shown otherwise.
