---
name: rust-errors-observability
description: Design error handling and observability in this Rust project - typed errors, context, propagation with ?, no panics on input, structured logs and spans, and metrics. Use when adding error types, handling failures, adding logging or tracing, or debugging production issues.
---

# Errors and observability

## Errors

1. **Libraries return typed errors:** an enum per module or crate{{if has "errors" "thiserror"}} with `#[derive(thiserror::Error)]`{{end}}, one variant per failure a caller may handle, `#[from]` or `#[source]` for the underlying error. Never `Result<T, String>` or `Box<dyn Error>` in a public library API.
2. **Applications add context:** {{if has "errors" "anyhow"}}`anyhow::Result` with `.context("loading config from {path}")` / `.with_context(|| ...)` at each layer{{else if has "errors" "eyre"}}`eyre::Result` with `.wrap_err(...)` at each layer{{else}}wrap errors with what was being done and with which input{{end}}, so the final message reads like a chain of causes.
3. **Propagate with `?`.** Handle an error only where you can do something about it (retry, fall back, map to a response); otherwise pass it up. Never `let _ = fallible();` or `.ok();` to drop an error silently.
4. **Do not panic on input,** I/O, or network results. `unwrap()` and `expect()` only for programmer invariants, with an `expect` message saying why it cannot fail.
5. **Retries** only for transient failures (timeouts, 503, connection reset), with exponential backoff, jitter, and a cap; never retry non-idempotent writes without an idempotency key.
{{- if has "app" "web"}}
6. **HTTP mapping** in one place: the error type implements {{if has "framework" "actix-web"}}`ResponseError`{{else}}`IntoResponse`{{end}}; clients get a stable code and a safe message, logs get the full chain.
{{- end}}
{{- if has "app" "cli"}}
6. **CLI exit:** `main` returns `Result` (or calls `std::process::exit` with a code); print the error chain to stderr once, without a backtrace by default, and exit non-zero.
{{- end}}

## Logging and tracing

{{if has "logging" "tracing"}}Use `tracing`:

- Initialize once in `main` with `tracing_subscriber` and an `EnvFilter` from `RUST_LOG`; JSON output in production.
- Fields, not formatted strings: `tracing::info!(note_id = %id, user_id = %user, "note created")`. `%` for Display, `?` for Debug.
- `#[tracing::instrument(skip(pool, password), fields(user_id = %user.id))]` on service functions; always `skip` large or secret arguments.
{{- if has "app" "web"}}
- A request span per request (`tower_http::trace::TraceLayer`) with method, route, status, and latency; propagate a request id header.
{{- end}}{{else if has "logging" "log"}}Use the `log` macros (`info!`, `warn!`, `error!`) with a single logger initialized in `main` (`env_logger` reads `RUST_LOG`); include ids and inputs in messages, never secrets.{{else}}No logging crate detected: use `tracing` with `tracing-subscriber` for services, and stderr messages for small CLIs; ask before adding a dependency.{{end}}

Levels: `error` for failures that need attention, `warn` for degraded but handled, `info` for business events, `debug`/`trace` for diagnosis. Log an error once, where it is handled, not at every layer. Never log passwords, tokens, keys, full request bodies, or personal data; wrap secrets in `secrecy::SecretString`.

## Metrics and health

{{if has "app" "web"}}Expose request rate, error rate, and latency per route (`metrics` + `metrics-exporter-prometheus`, or OpenTelemetry), plus pool usage. A `/health` (process up) and `/ready` (dependencies reachable) endpoint for orchestrators.{{else}}Count failures and durations of the main operations if the program runs long; report them in the exit summary or a metrics endpoint.{{end}}

## Review

For each error path: does the caller learn what failed and with which input? Is the cause logged exactly once? Could this message leak a secret or an internal path to a user?
