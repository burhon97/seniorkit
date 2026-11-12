---
name: typescript-backend-async
description: Write correct asynchronous and concurrent code in this TypeScript backend - transactions, race conditions, idempotency, timeouts, retries, and background work. Use when code runs in parallel, updates shared data, calls external services, or processes jobs or webhooks.
---

# Async, concurrency, and data integrity

Node runs your code on one thread, but requests interleave at every `await`. Any read-then-write across an `await` is a race.

## Rules

1. **Parallelize independent work** with `Promise.all` (or `Promise.allSettled` when partial failure is acceptable); never `await` in a loop over independent items. Bound concurrency for large batches (`p-limit` or chunks).
2. **Atomic writes.** Multi-step changes that must succeed together run in one transaction{{if has "orm" "prisma"}} (`prisma.$transaction`){{else if has "orm" "drizzle"}} (`db.transaction`){{end}}. Never call external services inside a transaction.
3. **No lost updates.** Replace read-modify-write with a single conditional update (`UPDATE ... SET stock = stock - 1 WHERE stock > 0`), a unique constraint, or optimistic locking with a version column. Let the database enforce invariants.
4. **Idempotency.** Endpoints that create or charge accept an idempotency key or use a natural unique key; webhook and job handlers tolerate duplicate delivery.
5. **Timeouts everywhere.** Every outbound call has a timeout (`AbortSignal.timeout(ms)`); a hung dependency must not hang the request.
6. **Retries** only for idempotent operations and transient errors, with exponential backoff, jitter, and a cap.
7. **Background work** does not run in a request handler after the response or in a bare `setTimeout`; use the existing queue or job runner so it survives restarts and can retry.
8. **Shutdown.** On `SIGTERM`, stop accepting requests, finish in-flight work, and close database and queue connections.
9. **No blocking the event loop.** Avoid sync file/crypto APIs and large JSON or regex work on hot paths; move CPU-heavy work to a worker or job.

## Review questions

- What happens if this runs twice at the same time? Twice in a row?
- What happens if the external call hangs, fails, or succeeds after we time out?
- Which invariant does the database enforce, and which only the code?

## Test

Write a test that runs the operation concurrently (`Promise.all` of two calls) and asserts the invariant holds, plus tests for timeout and duplicate delivery.
