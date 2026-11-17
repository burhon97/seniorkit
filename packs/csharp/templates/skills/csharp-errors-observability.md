---
name: csharp-errors-observability
description: Handle errors, logging, and observability in this .NET project like a senior engineer - specific exceptions, one ProblemDetails mapping, ILogger message templates without secrets, correlation ids, health checks, metrics, traces, and timeouts. Use when adding error handling, logging, metrics, or debugging production failures.
---

# Errors and observability

Find the existing exception types, handlers, and logging setup{{if has "logging" "serilog"}} (Serilog){{end}} and use them; never add `Console.WriteLine` or a second logging pipeline.

## Errors

1. **Specific exceptions.** Services throw small exception types that carry meaning (`ItemNotFoundException`, `ConflictException`), never HTTP types. For expected failures on hot paths, a result type is fine; be consistent with the code around you.
2. **Map once.**{{if has "framework" "aspnetcore"}} `builder.Services.AddProblemDetails()` plus one `IExceptionHandler` turns domain exceptions into `ProblemDetails` with the right status; `app.UseExceptionHandler()` handles the rest as 500 with a generic message.{{else}} Catch at the top of each entry point (the command handler, the message loop, `Main`), log once, and turn the failure into an exit code or a retry.{{end}} No stack traces or exception messages reach users.
3. **Keep the cause:** `throw new PaymentException($"Charge failed for order {id}", ex);` and rethrow with `throw;`, never `throw ex;`.
4. **Never swallow.** No empty `catch`, no `catch (Exception) { return null; }`. Catch only what you can handle; `OperationCanceledException` from a cancelled request is not an error.
5. **Guard arguments** at public boundaries with `ArgumentNullException.ThrowIfNull(x)` and `ArgumentOutOfRangeException.ThrowIfNegative(n)`.
6. **Dispose on every path** with `using`; `finally` for anything else that must run.

## Logging

- Inject `ILogger<T>` and use message templates with named holes: `logger.LogInformation("Order {OrderId} paid", id)`, never interpolation (it defeats structured logging). For hot paths use `[LoggerMessage]` source-generated methods.
- Log an exception once, where it is handled, passing it as the first argument: `logger.LogError(ex, "Charge failed for {OrderId}", id)`.
- Pick the level honestly: `Information` for business events, `Warning` for recoverable problems, `Error` for failures that need attention, `Debug` for detail.
- Keep a correlation id: the trace id (`Activity.Current?.TraceId`) is in every log scope{{if has "framework" "aspnetcore"}} and in `ProblemDetails.Extensions["traceId"]`{{end}}.
- Never log passwords, tokens, connection strings, full request bodies, or personal data.

## Observability

- Health checks: `AddHealthChecks()` with a check for the database and each critical dependency{{if has "framework" "aspnetcore"}}; map separate liveness and readiness endpoints (`MapHealthChecks("/health/ready", ...)`){{end}}.
- Timeouts on every outbound call: `HttpClient.Timeout` or a resilience pipeline (`AddStandardResilienceHandler()` from Microsoft.Extensions.Http.Resilience) with retries only for idempotent requests{{if has "orm" "efcore"}}, and a command timeout on the database{{end}}.
- Metrics and traces through OpenTelemetry (`AddOpenTelemetry().WithMetrics(...).WithTracing(...)`) if the project uses it: latency and error rate per endpoint and dependency. Add a custom `Meter` counter for business events that matter.

## Done when

Each failure path returns the right status or exit code, logs once with context, and is covered by a test; `dotnet test` passes with no new warnings.
