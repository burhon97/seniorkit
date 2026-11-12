---
name: python-errors-observability
description: Handle errors, logging, and observability in this Python service like a senior engineer - domain exceptions, one HTTP mapping, structured logs without secrets, request ids, health checks, and timeouts. Use when adding error handling, logging, metrics, or debugging production failures.
---

# Errors and observability

Framework: {{facet "framework"}}. Find the existing exception classes, handlers, and logging config and use them; never add `print()` or a second logging setup.

## Errors

1. **Domain exceptions.** Services raise small exception classes (`NotFound`, `Conflict`, `PermissionDenied`) that carry meaning, never HTTP responses.
2. **Map once.** {{if has "framework" "fastapi"}}Register `@app.exception_handler(DomainError)` handlers{{else if has "framework" "django"}}Use DRF's exception handler or a middleware{{else}}Register `@app.errorhandler` handlers{{end}} that translate domain exceptions to status codes and a generic client message. Unknown exceptions become 500 without details.
3. **Chain, don't lose:** `raise ServiceError("charge failed") from err`.
4. **Never `except Exception: pass`.** Catch the narrowest exception you can handle; otherwise let it propagate. Bare `except:` is a bug.
5. **Validate at the edge** so errors deep inside are bugs, not bad input.

## Logging

- Use `logging.getLogger(__name__)` with structured output (JSON formatter or structlog, whichever exists) and key-value context via `extra=`.
- Log an exception once, where it is handled, with `logger.exception(...)` to keep the traceback.
- Attach a request id in middleware (from a header or generated) to every log record and return it in the response.
- Never log passwords, tokens, secrets, full request bodies, or personal data.
- Use `%`-style lazy arguments (`logger.info("loaded %s", item_id)`), not f-strings, in hot paths.

## Observability

- Liveness and readiness endpoints; readiness checks the database.
- Timeouts on every outbound call (`httpx.Client(timeout=...)`; `requests` without `timeout` is a bug) and on database statements.
- Metrics or traces through the existing setup (OpenTelemetry, Prometheus, Sentry) for latency and error rate per endpoint.

## Done when

Each failure path returns the right status, logs once with context, and is covered by a test; the linter passes.
