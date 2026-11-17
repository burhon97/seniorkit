---
name: php-errors-observability
description: Handle errors, logging, and observability in this PHP project like a senior engineer - exceptions, one place that renders them, structured PSR-3 logs without secrets, and health checks. Use when adding error handling, logging, a health endpoint, or debugging a production failure.
---

# Errors and observability

Framework: laravel. Use the existing exception classes, handler, and logger; never add `echo`, `var_dump`, or a second logger.

## Errors

1. **Exceptions, not return codes.** Domain code throws small exception classes (`InvoiceNotFound`, `PaymentDeclined`); wrap lower-level ones with context (`new InvoiceSyncFailed('sync invoice 42', previous: $e)`).
2. **Map once.** Render or report them in `bootstrap/app.php` (`->withExceptions(fn (Exceptions $e) => $e->render(...))`), or with `render()`/`report()` on the exception. Unknown errors become 500 with a generic message; the details go to the log.
3. **Never swallow.** No empty `catch`, no `@` operator, no `catch (\Throwable)` that continues as if nothing happened.
4. **Debug off in production:** `APP_DEBUG=false`.

## Logging

- Log through PSR-3 (`Log::` or an injected `LoggerInterface`, JSON channel in production) with a message and a context array, not string concatenation.
- Attach a request ID to every log line and return it in a response header.
- Log each error once, where it is handled, with the exception and context (user id, record id, operation).
- Never log passwords, tokens, cookies, full request bodies, or personal data.

## Observability

- A cheap health route and a readiness check that touches the database and cache (Laravel's `/up`, extended with your dependencies).
- Set timeouts on every outbound HTTP call (Guzzle `timeout`, `connect_timeout`), `Http::timeout()` and every queue job (`$timeout`, `$tries`, backoff).
- Report exceptions to the existing tracker (Sentry, Flare, Bugsnag) if one is configured.

## Done when

Each failure path returns the right status with a generic message, logs once with context, and is covered by a test.
