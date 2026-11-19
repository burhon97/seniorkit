---
name: dart-server-testing
description: Write tests for this Dart server that pin behavior - unit tests for services and handler tests over HTTP, covering validation, authorization, and failure paths. Use when adding or fixing server tests.
---

# Server testing

Runner: package:test with mocktail. Tests live in `test/` mirroring `lib/` and `routes/`.

## Layers

1. **Services** with fakes for repositories and clients; plain inputs and outputs.
2. **Handlers** by calling `onRequest(context)` with a mocked `RequestContext` that returns the request and the provided dependencies; assert status, body, and headers.
3. **Database** code against a real database of the same engine, reset between tests.

## Cases every endpoint needs

- Success with the exact response shape.
- Each invalid field (400), unauthenticated (401), another user's record (403/404), not found, wrong method (405).
- A downstream failure (generic 500, logged).

## How

- One behavior per test, grouped with `group`; fresh fakes in `setUp`.
- No real delays: inject clocks; use `fakeAsync` for timeouts.

## Prove it

Break the code (remove an authorization check) and confirm a test fails, then restore it. Run:
```sh
dart test
```
