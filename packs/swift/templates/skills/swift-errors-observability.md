---
name: swift-errors-observability
description: Handle errors, logging, and observability in this Swift server - typed errors, one mapping to HTTP, structured swift-log logs without secrets, health checks, and metrics. Use when adding error handling, logging, a health endpoint, or debugging a production failure.
---

# Errors and observability

Framework: {{facet "framework"}}. Use the existing error types, middleware, and logger; never add `print` or a second logging setup.

## Errors

1. **Typed errors.** Domain code throws small `enum`s or structs conforming to `Error` (`NoteError.notFound(id)`), with context, never strings.
2. **Map once.** {{if has "framework" "vapor"}}Conform domain errors to `AbortError` (status and a safe `reason`) or translate them in one `ErrorMiddleware`.{{else}}Conform domain errors to `HTTPResponseError`, or translate them in one middleware.{{end}} Unknown errors become 500 with a generic message; the details go to the log.
3. **Never swallow.** No empty `catch { }`, no `try?` that hides a failure the caller must know about.
4. **Fail fast at startup** when configuration is missing (`guard let url = Environment.get("DATABASE_URL") else { fatalError(...) }` is acceptable only in `configure`).

## Logging

- swift-log through `req.logger` (request-scoped, with the request id) or `app.logger`; structured metadata (`req.logger.info("note created", metadata: ["id": "\(id)"])`), never string-concatenated secrets.
- Log each error once, where it is handled, with context; never log tokens, passwords, or personal data.
- Production log level from the environment (`LOG_LEVEL`), `info` or above.

## Observability

- A cheap liveness route and a readiness route that checks the database.
- Timeouts on every outbound call; metrics (swift-metrics with Prometheus) and traces (swift-distributed-tracing / OpenTelemetry) if the project already has them.

## Done when

Each failure path returns the right status with a generic message, logs once with context, and is covered by a test.
