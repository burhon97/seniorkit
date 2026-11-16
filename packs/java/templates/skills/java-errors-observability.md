---
name: java-errors-observability
description: Handle errors, logging, and observability in this Java service like a senior engineer - domain exceptions, one HTTP mapping, SLF4J structured logs without secrets, request ids, health checks, metrics, and timeouts. Use when adding error handling, logging, metrics, or debugging production failures.
---

# Errors and observability

Framework: {{facet "framework"}}. Find the existing exception classes, handlers, and logging configuration and use them; never add `System.out` or a second logging setup.

## Errors

1. **Domain exceptions.** Services throw small unchecked exceptions that carry meaning (`NotFoundException`, `ConflictException`), never HTTP types.
2. **Map once.** {{if has "framework" "spring-boot"}}One `@RestControllerAdvice` turns domain exceptions into `ProblemDetail` responses{{else if has "framework" "quarkus"}}One `@ServerExceptionMapper` per domain exception{{else}}One `ExceptionHandler` bean per domain exception{{end}}; unknown exceptions become 500 with a generic message and no stack trace.
3. **Keep the cause:** `throw new PaymentException("charge failed for order " + id, e)`.
4. **Never swallow.** No empty `catch`, no `catch (Exception e) { return null; }`. Catch only what you can handle; let the rest propagate.
5. **Validate at the edge** so exceptions deep inside are bugs, not bad input.

## Logging

- `private static final Logger log = LoggerFactory.getLogger(Foo.class);` with placeholders: `log.info("order {} paid", id)`, never string concatenation.
- Log an exception once, where it is handled, passing it as the last argument to keep the stack trace.
- Put a request id in the MDC in a filter (from a header or generated), include it in the log pattern, and return it in the response.
- Never log passwords, tokens, secrets, full request bodies, or personal data.

## Observability

- Health endpoints for liveness and readiness{{if has "framework" "spring-boot"}} (Actuator `health` with the readiness group; expose only `health` and `info`){{end}}; readiness checks the database.
- Connect and read timeouts on every outbound client (`HttpClient.newBuilder().connectTimeout(...)`, `RestClient`/`WebClient` with timeouts) and a query timeout on the database.
- Metrics and traces through the existing setup (Micrometer, OpenTelemetry) for latency and error rate per endpoint.

## Done when

Each failure path returns the right status, logs once with context, and is covered by a test; `{{jvm "verify" "check"}}` passes.
