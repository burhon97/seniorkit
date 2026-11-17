---
name: typescript-backend-testing
description: Write backend tests in this TypeScript project - service unit tests and HTTP-level integration tests against a real database - that pin behavior, authorization, and failure paths. Use when adding or fixing tests for endpoints, services, or data access.
---

# Backend testing

Test runner: Vitest. Put tests next to existing ones and reuse their factories and setup.

## Layers

1. **Services (unit).** Pure business rules tested with plain inputs; fake only the boundaries (clock, external APIs), not the code under test.
2. **Endpoints (integration).** Call the real route through `Test.createTestingModule` and `supertest` against `app.getHttpServer()`, with the same global pipes, guards, and filters as `main.ts` and assert status, body shape, and side effects.
3. **Data access** runs against a real database of the same engine, never a mock of the ORM. Each test starts from a known state (transaction rollback or truncate).

## Cases every endpoint needs

- Success with the exact response shape (no extra fields leaked).
- Each invalid input (missing field, wrong type, too long, unknown field).
- Unauthenticated (401) and authenticated-but-not-allowed, including another user's resource (403/404).
- Not found, conflict/duplicate, and a downstream failure (500 with a generic message).
- Concurrency or idempotency where the code claims it.

## How

- Table-driven cases for input validation; one behavior per test, named for it (`rejects an expired token`).
- Build data with factories, not shared fixtures that tests mutate.
- Control time and randomness (fake clock, seeded ids) instead of sleeping.
- Mock HTTP to third parties at the network boundary (MSW, nock), and assert the request you sent.

## Prove it

Break the code (remove an auth check, skip validation) and confirm a test fails. Run:
```sh
npm test
```
