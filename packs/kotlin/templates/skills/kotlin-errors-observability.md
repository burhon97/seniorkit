---
name: kotlin-errors-observability
description: Handle errors, logging, and observability in this Kotlin service - domain exceptions or results, one mapping to HTTP, structured logs without secrets, health checks, and metrics. Use when adding error handling, logging, a health endpoint, or debugging a production failure.
---

# Errors and observability

Framework: {{facet "framework"}}. Use the existing exception types, error handler, and logger; never add `println` or a second logging setup.

## Errors

1. **Model expected failures.** Services return a `sealed interface` result (`NoteResult.NotFound`) or throw small domain exceptions (`class NoteNotFound(id: Long) : RuntimeException(...)`); wrap lower-level exceptions with context (`cause = e`).
2. **Map once.** {{if has "framework" "spring-boot"}}One `@RestControllerAdvice` turns them into `ProblemDetail` responses with the right status (`spring.mvc.problemdetails.enabled=true`).{{else}}The StatusPages plugin maps them (`exception<NoteNotFound> { call, _ -> call.respond(HttpStatusCode.NotFound, ErrorBody("not found")) }`).{{end}} Unknown exceptions become 500 with a generic body; the details go to the log.
3. **Never swallow.** No empty `catch`, no `runCatching { }.getOrNull()` that hides a failure; rethrow `CancellationException`.
4. **Fail fast at startup** on missing configuration ({{if has "framework" "spring-boot"}}`@ConfigurationProperties` with `@Validated`{{else}}`environment.config.property(...)` without defaults for secrets{{end}}).

## Logging

- SLF4J with structured fields ({{if has "framework" "spring-boot"}}`logging.structured.format.console=ecs` or a JSON encoder{{else}}Logback with a JSON encoder, and the `CallLogging` plugin{{end}}); messages with placeholders (`log.info("note created id={}", id)`), never string concatenation of secrets.
- A request ID ({{if has "framework" "spring-boot"}}Micrometer tracing / MDC{{else}}the `CallId` plugin with `callIdMdc`{{end}}) on every line and in a response header.
- Log each error once, where it is handled, with the exception and context; never log tokens, passwords, or personal data.

## Observability

- Liveness and readiness endpoints that check the database ({{if has "framework" "spring-boot"}}Actuator health groups, exposed alone{{else}}a `/health` route and the `MicrometerMetrics` plugin{{end}}).
- Timeouts on every outbound HTTP and database call; metrics for latency and errors per route through Micrometer or OpenTelemetry if configured.

## Done when

Each failure path returns the right status with a generic body, logs once with context, and is covered by a test.
