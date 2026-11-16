---
name: java-security
description: Secure this Java service against injection, broken authorization, unsafe deserialization, XXE, SSRF, path traversal, weak crypto, and secret leaks, and run OWASP dependency-check and SpotBugs find-sec-bugs. Use when writing or reviewing endpoints, security configuration, queries, file or network access, or configuration.
---

# Security

Framework: {{facet "framework"}}. Every endpoint is public and every input is hostile until validated.

## Rules

1. **Validate input** with Bean Validation on request DTOs (`@Valid`, `@NotBlank`, `@Size`, `@Pattern`); path and query parameters are input too.
2. **Authorize per resource.** {{if has "auth" "spring-security"}}Security rules end with `.anyRequest().authenticated()`; public paths are listed explicitly. {{end}}Check that the caller owns *this* record in the service and scope queries by owner; deny by default.
3. **SQL and JPQL** with bind parameters or derived queries only; never concatenate input into `createQuery`, `createNativeQuery`, `JdbcTemplate`, or `Statement`.
4. **Mass assignment:** map request DTOs to entities field by field; never bind a request body to an entity.
5. **Deserialization:** no `ObjectInputStream` or Jackson default typing on untrusted data; XML parsers with `disallow-doctype-decl` set.
6. **Commands:** `ProcessBuilder` with an argument list and an allowlist; never `Runtime.exec` with input or `sh -c`.
7. **Paths and uploads:** generate stored file names; resolve with `base.resolve(name).normalize()` and check `startsWith(base)`; limit upload size and type.
8. **SSRF:** user-supplied URLs go through a host allowlist that blocks private, loopback, and metadata addresses.
9. **Crypto:** `SecureRandom` for tokens; passwords via `BCryptPasswordEncoder` or Argon2; `AES/GCM/NoPadding`, never DES or ECB; `MessageDigest.isEqual` for secret comparison; JWTs with a pinned algorithm and validated `exp`/`iss`/`aud`.
10. **Configuration:** secrets as `${ENV_VAR}` placeholders, never in `application*` files; {{if has "framework" "spring-boot"}}Actuator exposes only `health` and `info`; {{end}}no stack traces in error responses; CSRF on for session or cookie auth.
11. **Responses:** generic errors, explicit DTO fields, security headers, CORS from an allowlist, rate limits on sign-in and password reset.

## Tools

```sh
{{jvm "org.owasp:dependency-check-maven:check" "dependencyCheckAnalyze"}}   # known-vulnerable dependencies (needs the plugin on Gradle)
{{jvm "com.github.spotbugs:spotbugs-maven-plugin:check" "spotbugsMain"}}   # with the find-sec-bugs plugin
```
Fix vulnerable dependencies by upgrading (or the BOM version); justify any accepted finding next to the suppression with a reason.
