---
name: php-testing
description: Write PHP tests in this project that pin behavior - Pest unit tests for logic and HTTP feature tests against a real database, covering validation, authorization, and failure paths. Use when adding or fixing tests.
---

# Testing

Runner: Pest. Put tests next to the existing ones in `tests/` and reuse their helpers, factories, and traits.

## Layers

1. **Unit** tests for pure logic (services, value objects, calculations); fake only the boundaries (clock, HTTP clients, mailers), never the class under test.
2. **Feature / HTTP** tests that call the real route (`$this->postJson('/api/invoices', [...])`) and assert status, JSON shape, and database state.
3. **Database** tests on the real engine with `RefreshDatabase` and model factories; never mock the ORM.

## Cases every endpoint needs

- Success with the exact response shape and no extra fields.
- Each validation rule failing (422 and the field's error).
- Unauthenticated (401), authenticated but not allowed (403), and another user's record (404).
- Not found, duplicate, and a downstream failure (generic 500, logged).

## How

- One behavior per test, named for it (`it rejects an expired token` / `test_rejects_expired_token`); data providers (`->with([...])`) for validation tables.
- Build data with factories, not shared fixtures that tests mutate.
- Fake time (`$this->travelTo()`) and outbound HTTP (`Http::fake()`, `Mail::fake()`, `Queue::fake()`) instead of sleeping or calling real services.
- Tests are independent: no order dependence, no shared state.

## Prove it

Break the code (remove an authorization check, skip a validation rule) and confirm a test fails, then restore it. Run:
```sh
composer test
```
