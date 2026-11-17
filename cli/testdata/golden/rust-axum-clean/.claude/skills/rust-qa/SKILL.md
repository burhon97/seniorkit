---
name: rust-qa
description: QA-test this Rust program as a user and an attacker would - run the real binary, exercise every endpoint or command on valid, malformed, huge, and hostile input, and check status or exit codes, error output, auth, files, panics, concurrency, and resource use. Use when QA-testing a feature or the whole program before a release.
---

# Rust QA

## Start it

```sh
cargo build --release
cargo run --release -- <args>
```

Find the binary and its configuration in the README and `.env.example`. Use a local or test database and fake external services only; never point the program at production data. Set `RUST_BACKTRACE=1` and `RUST_LOG=debug` so failures are visible. Run the server in the background, wait until it answers (`curl -s $BASE/health` if a health endpoint exists), and set `BASE` to the address it logs. If the port is taken, pick a free one; never stop a process you did not start.

## Endpoint matrix

Call each route with `curl -s -i` and check the status code, the body, and the headers:

| Case | Expect |
| --- | --- |
| Valid request | 2xx with exactly the documented fields |
| Missing, wrong-type, too-long, and unknown fields | 400 or 422 with field errors, nothing saved |
| Malformed JSON, wrong `Content-Type`, empty body | 400 or 415, not 500 |
| Signed out, expired or tampered token or cookie | 401 |
| Another user's resource | 403 or 404, never the data |
| Unknown id, non-numeric id, unknown route, wrong method | 404, 400, or 405 |
| Huge page size, body (10 MB), or upload | Capped, 400, or 413; not slow or 500 |
| `'; DROP TABLE x;--`, `<script>`, `../../etc/passwd` in every text field | Stored or rejected literally, never interpreted |
| Deeply nested JSON (`[[[[...]]]]` 10,000 levels) | 400, server stays up |
| 50 parallel writes (`seq 50 \| xargs -P50 -I{} curl ...`) | No duplicates, no 500s, 409 on conflicts |
| Database stopped | 5xx with a generic message; recovers when it is back |

## Also check

- Error bodies show no Rust error text, file paths, SQL, or backtraces.
- A panic in a handler does not kill the server or leak details (look for `panicked at` in the logs: each one is a bug).
- Cookies `HttpOnly`, `Secure`, `SameSite`; CORS answers only configured origins; slow clients (`curl --limit-rate 1`) time out instead of holding connections forever.
- SIGTERM finishes in-flight requests and exits cleanly; data survives a restart.
- Memory and file handles stay flat over a long or repeated run (`/usr/bin/time -v`, or `ps -o rss`).
- Run the existing suite: `cargo test --workspace`.

## Evidence

For each bug, record the exact command (`curl` with headers and body) and input, the status code or exit code, the output, and the relevant log lines or backtrace.
