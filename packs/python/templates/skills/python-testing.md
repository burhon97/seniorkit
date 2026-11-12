---
name: python-testing
description: Write production-grade Python tests in this service with pytest - fixtures, parametrized cases, API client tests, real-database integration tests, and mocks only at boundaries. Use when adding or fixing tests for endpoints, services, models, or tasks.
---

# Testing

Runner: {{if has "test" "pytest"}}pytest{{else}}none detected - ask the user to add pytest before writing tests; do not substitute another runner{{end}}. Put tests where the existing ones live and reuse their `conftest.py` fixtures and factories.

## Layers

1. **Services:** unit tests with plain inputs; fake only boundaries (clock, external APIs, email).
2. **Endpoints:** call the real app {{if has "framework" "fastapi"}}with `TestClient` or `httpx.AsyncClient(transport=ASGITransport(app))`, overriding dependencies via `app.dependency_overrides`{{else if has "framework" "django"}}with Django's test client or DRF's `APIClient` (`@pytest.mark.django_db` with pytest-django){{else}}with `app.test_client()`{{end}}; assert status, body shape, and side effects.
3. **Database:** run against the production engine{{if has "database" "postgres"}} (Postgres in Docker or Testcontainers){{end}}, isolated per test by a rolled-back transaction. Never mock the ORM.

## Cases every endpoint needs

Success with the exact response shape; each invalid input; unauthenticated; another user's resource (403/404); not found; conflict; and a downstream failure returning a generic 500.

## How

- `@pytest.mark.parametrize` for input variations, with ids that name the case.
- Fixtures for setup, factories (factory_boy or helpers) for data; no tests that depend on order or shared mutable state.
- Mock at the boundary with `monkeypatch` or `respx`/`responses` for HTTP; assert what was sent.
- Freeze time (`time-machine`/`freezegun`) instead of sleeping.
- One behavior per test, named for it: `test_rejects_expired_token`.

## Prove it

Break the code and confirm a test fails. Run:
```sh
{{py "pytest"}}
{{- if has "lint" "ruff"}}
{{py "ruff check ."}}
{{- end}}
{{- if has "lint" "mypy"}}
{{py "mypy ."}}
{{- end}}
```
