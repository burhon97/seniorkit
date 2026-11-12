---
name: go-errors-observability
description: Handle errors, logging, and observability in this Go service like a senior engineer - wrapped errors with %w, sentinel and typed errors, one HTTP mapping, structured slog logs, health checks, and timeouts. Use when adding error handling, logging, metrics, or debugging production failures.
---

# Errors and observability

Find the existing error types, logger, and middleware and use them; never add a second logger or `log.Printf` in request paths.

## Errors

1. **Wrap with context:** `return fmt.Errorf("load invoice %s: %w", id, err)`. Add what the caller does not know; do not repeat "failed to".
2. **Inspect with `errors.Is` / `errors.As`**, never by comparing strings. Expose sentinel errors (`var ErrNotFound = errors.New("not found")`) or typed errors from the domain layer.
3. **Handle once.** Either handle an error (retry, fallback, translate) or return it; logging and returning causes duplicate logs.
4. **Map to HTTP in one place** (a helper or middleware). Clients get a generic message and the right status; the wrapped error goes to the log.
5. **No panics for control flow.** Recover only in middleware at the top of a request or goroutine, log the stack, and return 500.
6. **Check every error**, including `Close`, `Rows.Err()`, and `json.Encoder.Encode`; `errcheck` in golangci-lint enforces it.

## Logging

- Use `log/slog` (or the existing structured logger) with key-value attributes: `logger.ErrorContext(ctx, "charge failed", "invoice_id", id, "err", err)`.
- Attach a request ID in middleware and carry it through `context.Context`; include it in every log line and the response header.
- Never log secrets, tokens, passwords, raw bodies, or personal data.
- Levels: Info for business events, Warn for handled anomalies, Error for failures someone must act on.

## Observability

- `/healthz` (liveness, no dependencies) and `/readyz` (checks database and critical dependencies).
- `http.Server` with `ReadHeaderTimeout`, `ReadTimeout`, `WriteTimeout`, `IdleTimeout`; outbound `http.Client` with a `Timeout`; queries with context deadlines.
- Metrics or traces (OpenTelemetry or Prometheus, whichever exists) for latency, errors, and saturation per route.
- Graceful shutdown: on SIGTERM, `srv.Shutdown(ctx)` with a deadline, then close the database.

## Done when

Every failure path returns the right status, logs once with context, and has a test; `go vet ./...` and the linter pass.
