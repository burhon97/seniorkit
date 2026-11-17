---
name: rust-testing
description: Write Rust tests in this project - unit tests next to the code, integration tests in tests/, edge and error cases, async tests, router tests, property and snapshot tests, and tests against a real database. Use when adding or fixing tests, or when a change touches business rules, parsing, handlers, data access, or error paths.
---

# Testing

Runner: {{if has "test" "nextest"}}`cargo nextest run --workspace` (doc tests separately with `cargo test --doc`){{else}}`cargo test --workspace`{{end}}.
{{- if or (has "test" "rstest") (has "test" "proptest") (has "test" "insta") (has "test" "testcontainers") (has "mock" "mockall") (has "mock" "wiremock")}} Test crates in use; follow their existing patterns:
{{if has "test" "rstest"}}
- `rstest`: fixtures and `#[case]` tables
{{- end}}{{if has "test" "proptest"}}
- `proptest`: property tests
{{- end}}{{if has "test" "insta"}}
- `insta`: snapshots (`cargo insta review`)
{{- end}}{{if has "test" "testcontainers"}}
- Testcontainers: real services in tests
{{- end}}{{if has "mock" "mockall"}}
- `mockall`: mocks of traits at boundaries
{{- end}}{{if has "mock" "wiremock"}}
- an HTTP mock server for outbound calls
{{- end}}
{{- else}} No test crates beyond std; ask before adding one.{{end}}

## Where tests go

- **Unit tests** in `#[cfg(test)] mod tests { use super::*; ... }` at the bottom of the file they test; they can reach private items, but test behavior, not internals.
- **Integration tests** in `tests/*.rs`: they use only the public API, like a real caller. Shared helpers go in `tests/common/mod.rs`.
- **Doc tests** in `///` examples on public items; they must compile and pass.

## What to test

1. **Every behavior change** with a test that fails without it; reproduce a bug with a failing test before fixing it.
2. **Edges:** empty input, one element, maximum length or value, zero, negative, `u64::MAX` and overflow, non-ASCII and invalid UTF-8, and duplicate keys.
3. **Every error variant:** assert the variant with `matches!(err, MyError::NotFound { .. })` or `assert!(matches!(...))`, not only `is_err()`. Use `#[should_panic(expected = "...")]` only for documented panics.
4. **Round trips and invariants** with property tests: `parse(format(x)) == x`, sorting is idempotent, a serializer accepts what it produced.
5. **Time and randomness** injected (a clock trait or passed `now`, a seeded RNG in tests), never sleeps or wall-clock asserts.
{{- if has "runtime" "tokio"}}

## Async

`#[tokio::test]` for async tests; `#[tokio::test(start_paused = true)]` with `tokio::time::advance` for timeouts and retries. Add `flavor = "multi_thread"` when the code under test spawns tasks.
{{- end}}
{{- if has "app" "web"}}

## Handlers

{{if has "framework" "axum"}}Build the real `Router` with test state and call it with `tower::ServiceExt::oneshot(Request::builder().uri("/notes").method("POST").header("content-type", "application/json").body(Body::from(json))...)`; read the body with `axum::body::to_bytes` and assert status, headers, and JSON.{{else if has "framework" "actix-web"}}Use `actix_web::test::init_service(App::new()...)`, `TestRequest::post().uri(..).set_json(..)`, and `call_service`, asserting status and body.{{else}}Call the real router or server with test state, not handler functions directly.{{end}} Cover success, each validation error, unauthenticated, another user's resource, not found, and an oversized body.
{{- end}}
{{- if has "db_access" "sqlx"}}

## Database

`#[sqlx::test]` gives each test its own fresh database with migrations applied (set `DATABASE_URL` to a test server); use fixtures for seed data. Never mock the database layer for SQL you wrote.
{{- else if facet "db_access"}}

## Database

Test queries against the real engine{{if has "test" "testcontainers"}} (Testcontainers){{end}} with migrations applied, each test in its own transaction or schema.
{{- end}}

## Style

Name tests for the behavior (`rejects_empty_title`), one behavior per test, arrange-act-assert. `assert_eq!(actual, expected)` with values that print clearly; no logic or loops that could hide a failure. Keep tests independent of order and of each other's data; they run in parallel.
