---
name: php-testing
description: Write PHP tests in this project that pin behavior - {{if has "test" "pest"}}Pest{{else}}PHPUnit{{end}} unit tests for logic and HTTP feature tests against a real database, covering validation, authorization, and failure paths. Use when adding or fixing tests.
---

# Testing

Runner: {{if has "test" "pest"}}Pest{{else if has "test" "phpunit"}}PHPUnit{{else}}none detected - ask the user to add Pest or PHPUnit before writing tests; never substitute another tool{{end}}. Put tests next to the existing ones in `tests/` and reuse their helpers, factories, and traits.

## Layers

1. **Unit** tests for pure logic (services, value objects, calculations); fake only the boundaries (clock, HTTP clients, mailers), never the class under test.
2. **Feature / HTTP** tests that call the real route{{if has "framework" "laravel"}} (`$this->postJson('/api/invoices', [...])`){{else if has "framework" "symfony"}} (`WebTestCase`, `$client->jsonRequest()`){{else if has "framework" "wordpress"}} (WP_UnitTestCase with `rest_do_request()` or `_handle_ajax()`){{end}} and assert status, JSON shape, and database state.
3. **Database** tests on the real engine{{if has "framework" "laravel"}} with `RefreshDatabase` and model factories{{else if has "framework" "symfony"}} with a test database and DAMA DoctrineTestBundle or transactions{{end}}; never mock the ORM.

## Cases every endpoint needs

- Success with the exact response shape and no extra fields.
- Each validation rule failing (422 and the field's error).
- Unauthenticated (401), authenticated but not allowed (403), and another user's record (404).
- Not found, duplicate, and a downstream failure (generic 500, logged).

## How

- One behavior per test, named for it (`it rejects an expired token` / `test_rejects_expired_token`); data providers{{if has "test" "pest"}} (`->with([...])`){{end}} for validation tables.
- Build data with factories, not shared fixtures that tests mutate.
- Fake time ({{if has "framework" "laravel"}}`$this->travelTo()`{{else}}a clock interface{{end}}) and outbound HTTP ({{if has "framework" "laravel"}}`Http::fake()`, `Mail::fake()`, `Queue::fake()`{{else}}a mock HTTP client{{end}}) instead of sleeping or calling real services.
- Tests are independent: no order dependence, no shared state.

## Prove it

Break the code (remove an authorization check, skip a validation rule) and confirm a test fails, then restore it. Run:
```sh
{{if has "composer_script" "test"}}composer test{{else if has "entry" "artisan"}}php artisan test{{else}}./vendor/bin/{{if has "test" "pest"}}pest{{else}}phpunit{{end}}{{end}}
```
