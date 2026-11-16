---
name: c-security
description: Secure this C code against buffer overflows, format-string bugs, command and SQL injection, integer overflow, weak crypto, disabled TLS checks, unsafe temp files and privileges, and leaked secrets, and harden the build. Use when writing or reviewing code that handles input, files, processes, the network, crypto, or privileges.
---

# Security

Every byte from a file, socket, argv, or the environment is attacker-controlled until validated. In C a single unchecked length is code execution.

## Rules

1. **Memory:** follow the `c-memory-safety` skill: sizes with every buffer, bounded string functions, overflow-checked size arithmetic.
2. **Format strings:** always a literal format: `printf("%s", s)`, `syslog(LOG_ERR, "%s", s)`.
3. **Commands:** no `system` or `popen` with built strings. Use `posix_spawn` or `fork` + `execv` with an argument array and a fixed program path; validate arguments against an allowlist; clear the environment you pass.
4. **SQL:** {{if has "database" "sqlite"}}`sqlite3_prepare_v2` with `?` placeholders and `sqlite3_bind_*`; never `sqlite3_exec` or `sqlite3_mprintf("%s")` with input{{else if has "database" "postgres"}}`PQexecParams` or prepared statements; never `PQexec` with formatted input{{else}}prepared statements with bound parameters; never format input into SQL{{end}}.
5. **Paths:** open with `openat` relative to a trusted directory fd and `O_NOFOLLOW`, or `realpath` and check the prefix; reject `..` in user-supplied names. Temporary files with `mkstemp`, never `tmpnam` or `mktemp`.
6. **Permissions and privileges:** explicit modes (`0600` private, `0644`/`0755` shared), never `umask(0)` or world-writable files. Drop privileges early: `setgroups`, then `setgid`, then `setuid`, checking each result; `chdir("/")` after `chroot`.
7. **Crypto:** {{if has "crypto" "openssl"}}OpenSSL's EVP API with `EVP_aes_256_gcm` or `EVP_chacha20_poly1305` and `RAND_bytes`{{else}}a maintained library (libsodium or OpenSSL EVP) with an AEAD cipher{{end}}; never DES, RC4, ECB, MD5, or SHA-1 for security; randomness from `getrandom` or `arc4random_buf`, never `rand`; compare MACs with `CRYPTO_memcmp` or a constant-time loop.
8. **TLS:** keep peer verification on and set the expected host name (`SSL_set1_host`{{if has "http" "libcurl"}}; with libcurl leave `CURLOPT_SSL_VERIFYPEER` and `CURLOPT_SSL_VERIFYHOST` at their defaults{{end}}); minimum TLS 1.2.
9. **Secrets:** never in source, headers, or logs; read them from the environment or a `0600` file, and wipe them with `explicit_bzero` after use.
10. **Network input:** cap message sizes before allocating, set socket timeouts, and treat length fields as untrusted (check them against what was actually received).

## Harden the build

- Warnings: `-Wall -Wextra -Wformat=2 -Wconversion -Werror` in CI.
- Hardening: `-D_FORTIFY_SOURCE=3 -O2 -fstack-protector-strong -fPIE -pie -Wl,-z,relro,-z,now`.
- Analysis: {{if has "lint" "clang-tidy"}}`clang-tidy -p build` with `bugprone-*`, `cert-*`, and `clang-analyzer-*`{{else if has "lint" "cppcheck"}}`cppcheck --enable=warning,portability`{{else}}`clang-tidy` with `bugprone-*`, `cert-*`, and `clang-analyzer-*`, or cppcheck{{end}}; `scan-build` for deeper paths.

## Review

For each input: where is its length checked, and what happens at length 0, the maximum, and one past it? Treat any finding from the sanitizers, the fuzzer, or the analyzer as a bug until shown otherwise; justify any suppression next to it.
