---
name: php-errors-observability
description: Handle errors, logging, and observability in this PHP project like a senior engineer - exceptions, one place that renders them, structured PSR-3 logs without secrets, and health checks. Use when adding error handling, logging, a health endpoint, or debugging a production failure.
---

# Errors and observability

Framework: {{facet "framework"}}. Use the existing exception classes, handler, and logger; never add `echo`, `var_dump`, or a second logger.

## Errors

1. **Exceptions, not return codes.** Domain code throws small exception classes (`InvoiceNotFound`, `PaymentDeclined`); wrap lower-level ones with context (`new InvoiceSyncFailed('sync invoice 42', previous: $e)`).
2. **Map once.** {{if has "framework" "laravel"}}Render or report them in `bootstrap/app.php` (`->withExceptions(fn (Exceptions $e) => $e->render(...))`), or with `render()`/`report()` on the exception.{{else if has "framework" "symfony"}}Map them in one `kernel.exception` listener (or `#[WithHttpStatus]` on the exception class).{{else if has "framework" "wordpress"}}Return `WP_Error` from functions and REST callbacks; check it with `is_wp_error()`.{{else}}One error middleware turns exceptions into a generic response with the right status.{{end}} Unknown errors become 500 with a generic message; the details go to the log.
3. **Never swallow.** No empty `catch`, no `@` operator, no `catch (\Throwable)` that continues as if nothing happened.
4. **Debug off in production:** {{if has "framework" "laravel"}}`APP_DEBUG=false`{{else if has "framework" "symfony"}}`APP_ENV=prod`, `APP_DEBUG=0`{{else if has "framework" "wordpress"}}`WP_DEBUG_DISPLAY` false, `WP_DEBUG_LOG` true{{else}}`display_errors=0`, `log_errors=1`{{end}}.

## Logging

- Log through PSR-3 ({{if has "framework" "laravel"}}`Log::` or an injected `LoggerInterface`, JSON channel in production{{else if has "framework" "symfony"}}Monolog via `LoggerInterface`, JSON formatter in production{{else if has "framework" "wordpress"}}`error_log()` or the site's logger{{else}}Monolog{{end}}) with a message and a context array, not string concatenation.
- Attach a request ID to every log line and return it in a response header.
- Log each error once, where it is handled, with the exception and context (user id, record id, operation).
- Never log passwords, tokens, cookies, full request bodies, or personal data.

## Observability

- A cheap health route and a readiness check that touches the database and cache{{if has "framework" "laravel"}} (Laravel's `/up`, extended with your dependencies){{end}}.
- Set timeouts on every outbound HTTP call (Guzzle `timeout`, `connect_timeout`){{if has "framework" "laravel"}}, `Http::timeout()`{{end}} and every queue job (`$timeout`, `$tries`, backoff).
- Report exceptions to the existing tracker (Sentry, Flare, Bugsnag) if one is configured.

## Done when

Each failure path returns the right status with a generic message, logs once with context, and is covered by a test.
