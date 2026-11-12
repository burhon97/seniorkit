---
name: python-concurrency
description: Write correct async and concurrent Python in this service - async vs sync boundaries, blocking calls, task groups, timeouts, transactions, race conditions, idempotency, and background jobs. Use when writing async code, running work in parallel, updating shared data, or processing jobs and webhooks.
---

# Concurrency and data integrity

Framework: django. Concurrent requests race in the database even when your code is single-threaded.

## Async rules

1. Views are synchronous by default; do not mix in `async` unless the stack is async end to end (use `sync_to_async` at the boundary).
2. Run independent outbound calls concurrently only through a bounded pool (`concurrent.futures.ThreadPoolExecutor(max_workers=n)`), with timeouts.

## Data integrity

1. **Transactions** around multi-step writes (`transaction.atomic()`); never call external services inside one.
2. **No lost updates.** Replace read-modify-write with conditional updates (`F("stock") - 1` with a filter, or `select_for_update()`), unique constraints, or a version column.
3. **Idempotency.** Create/charge endpoints accept an idempotency key; job and webhook handlers tolerate duplicate delivery.
4. **Retries** only for idempotent operations and transient errors, with backoff, jitter, and a cap.
5. **Background work** goes to the existing task queue (Celery, RQ, arq, or the framework's), not threads started in a request; pass ids, not ORM objects.

## Review questions

What happens if this runs twice at once? If the external call hangs or succeeds after a timeout? Which invariant does the database enforce?

## Test

Add a test that runs the operation concurrently and asserts the invariant, plus tests for timeout and duplicate delivery.
