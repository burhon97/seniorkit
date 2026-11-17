---
name: cpp-security
description: Secure this C++ code against memory corruption and lifetime bugs, format-string bugs, command and SQL injection, integer overflow, weak crypto, disabled TLS checks, unsafe files and privileges, and leaked secrets, and harden the build. Use when writing or reviewing code that handles input, files, processes, the network, crypto, or privileges.
---

# Security

Every byte from a file, socket, argv, or the environment is attacker-controlled until validated. C++ is as unforgiving as C at the boundaries: one unchecked size or dangling view is code execution.

## Rules

1. **Memory and lifetimes:** follow the `cpp-memory-safety` skill: RAII ownership, no views of temporaries, checked indexes from input, overflow-checked size arithmetic.
2. **Strings:** `std::string` and `std::getline`; never `gets`, `strcpy`, `strcat`, `sprintf`, or `scanf("%s")`. When a C API needs a buffer, pass its size and check the result.
3. **Format strings:** a literal format for `printf`-family calls and `syslog` (`std::printf("%s", s.c_str())`); prefer `std::format`, and never pass user text to `std::vformat`.
4. **Commands:** no `system` or `popen` with built strings. Use `posix_spawn` or `fork` + `execv` with an argument array and a fixed program path; validate arguments against an allowlist; pass a minimal environment.
5. **SQL:** prepared statements with bound parameters; never concatenate input into SQL.
6. **Paths:** resolve input paths with `std::filesystem::weakly_canonical` and check that the result is inside the base directory; refuse symlinks where it matters (`O_NOFOLLOW`). Temporary files with `mkstemp`, never `tmpnam` or `mktemp`.
7. **Permissions and privileges:** explicit narrow modes (`0600` or `perms::owner_read | perms::owner_write` for private files), never `umask(0)`, `0777`, or `perms::all`. Drop privileges early: `setgroups`, then `setgid`, then `setuid`, checking each result.
8. **Crypto:** a maintained library (libsodium or OpenSSL EVP) with an AEAD cipher; never DES, RC4, ECB, MD5, or SHA-1 for security. Keys, tokens, and nonces from the OS CSPRNG, never `rand()`, `std::mt19937`, or `std::default_random_engine`. Compare MACs in constant time (`CRYPTO_memcmp`).
9. **TLS:** keep peer verification on and set the expected host name; minimum TLS 1.2.
10. **Secrets:** never in source, headers, or logs; read them from the environment or a `0600` file, and wipe buffers that held them with `OPENSSL_cleanse` or `explicit_bzero` (a plain `memset` or `std::fill` can be optimized away).
11. **Network input:** cap message sizes before allocating, set timeouts on every socket and request, and treat length fields as untrusted (check them against what was actually received). Deserializers reject unknown or oversized fields.

## Harden the build

- Warnings: `-Wall -Wextra -Wpedantic -Wconversion -Wshadow -Wnon-virtual-dtor -Werror` in CI.
- Hardening: `-D_FORTIFY_SOURCE=3 -O2 -fstack-protector-strong -fPIE -pie -Wl,-z,relro,-z,now`, plus `-D_GLIBCXX_ASSERTIONS` (libstdc++) or the libc++ hardening mode.
- Analysis: `clang-tidy -p build` with `bugprone-*`, `cert-*`, `cppcoreguidelines-*`, and `clang-analyzer-*`.

## Review

For each input: where is its size checked, what owns the memory it lands in, and what happens at size 0, the maximum, and one past it? Treat any finding from the sanitizers, the fuzzer, or the analyzer as a bug until shown otherwise; justify any suppression next to it.
