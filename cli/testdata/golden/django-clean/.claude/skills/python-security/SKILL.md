---
name: python-security
description: Secure this Python service against injection, broken authorization, SSRF, unsafe deserialization, path traversal, weak crypto, and secret leaks, and run pip-audit and bandit. Use when writing or reviewing endpoints, auth, queries, file or network access, or configuration.
---

# Security

Framework: django. Every endpoint is public and every input is hostile until validated.

## Rules

1. **Validate input** with forms or serializers (`is_valid(raise_exception=True)`); use only validated data.
2. **Authorize per resource.** Check that the caller may act on *this* record and scope queries by owner; deny by default.
3. **SQL** through the ORM or bound parameters only; never pass input to `raw()`, `extra()`, or `RawSQL` with string formatting.
4. **Mass assignment:** set allowed fields explicitly (serializer `fields`, never `"__all__"` for writes); never `Model(**request_data)`.
5. **Commands:** `subprocess.run([...], check=True)` with a list; never `shell=True` with input, never `os.system`.
6. **Deserialization:** never `pickle`, `marshal`, or `yaml.load` on untrusted data; use `yaml.safe_load` and JSON.
7. **Paths:** resolve with `Path(base, name).resolve()` and check `is_relative_to(base)`; never use client filenames directly.
8. **SSRF:** user-supplied URLs go through a host allowlist and block private, loopback, and metadata addresses.
9. **Crypto:** `secrets` for tokens, never `random`; passwords via the framework hasher or argon2/bcrypt; `hmac.compare_digest` for secrets; JWTs with a pinned algorithm and validated `exp`/`aud`.
10. **Secrets** from env, validated at startup, never logged or returned; `DEBUG` off in production, `ALLOWED_HOSTS` set, secure cookie settings on.
11. **Responses:** generic errors, explicit response fields, security headers, strict CORS, rate limits on auth endpoints.

## Tools

```sh
pip-audit   # inside the project environment
poetry run bandit -r .
```
Fix vulnerable dependencies by upgrading; justify any accepted bandit finding inline with `# nosec B<id>` and a reason.
