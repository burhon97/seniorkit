---
name: swift-testing
description: Write Swift tests for this server that pin behavior - {{if has "test" "swift-testing"}}Swift Testing{{else}}XCTest{{end}} unit tests, route tests through the framework's testing library, and database tests, covering validation, authorization, and failure paths. Use when adding or fixing tests.
---

# Testing

Framework: {{if has "test" "swift-testing"}}Swift Testing (`@Test`, `#expect`, `#require`){{else if has "test" "xctest"}}XCTest{{else}}none yet - ask the user before adding Swift Testing{{end}}. Tests live under `Tests/`; reuse the existing helpers.

## Layers

1. **Unit** tests for services and domain logic with fakes for their dependencies (protocols with test implementations), never the type under test.
2. **Route** tests {{if has "framework" "vapor"}}with `VaporTesting`: `try await withApp(configure: configure) { app in try await app.testing().test(.GET, "notes/1") { res async in #expect(res.status == .notFound) } }`{{else}}with `HummingbirdTesting`: `try await app.test(.router) { client in ... }`{{end}}; assert status, body, and headers.
3. **Database** tests against a test database of the production engine, migrated before and reverted or reset after each test.

## Cases every endpoint needs

- Success with the exact response shape.
- Each invalid field (400/422), unauthenticated (401), another user's record (403/404), not found, conflict.
- A downstream failure (generic 500, logged).

## How

- One behavior per test, named for it (`@Test("rejects a blank title")`); parameterized tests (`@Test(arguments: [...])`) for validation tables.
- No sleeps: inject clocks and fakes.
- Tests are independent and can run in parallel; no shared mutable state.

## Prove it

Break the code (remove an authorization check, drop a validation) and confirm a test fails, then restore it. Run:
```sh
swift test
```
