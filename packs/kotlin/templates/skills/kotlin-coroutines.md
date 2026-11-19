---
name: kotlin-coroutines
description: Write correct concurrent code in this Kotlin service with coroutines - structured concurrency, dispatchers, cancellation, timeouts, Flow, and shared state. Use when code runs in parallel, calls other services, streams data, or runs background jobs.
---

# Coroutines and concurrency

Every coroutine belongs to a scope that ends it. Leaks, swallowed cancellation, and blocked threads are bugs.

## Rules

1. **Structured concurrency.** Run parallel work with `coroutineScope { val a = async { ... }; val b = async { ... }; a.await() to b.await() }`; one failure cancels the rest. Never `GlobalScope`.
2. **Background work** runs in an injected application `CoroutineScope` (with a `SupervisorJob`) that is cancelled on shutdown{{if has "framework" "ktor"}} (`environment.monitor.subscribe(ApplicationStopped)`){{end}}, or in the existing job queue so it survives restarts.
3. **Dispatchers.** Blocking calls (JDBC, file I/O, legacy SDKs) go in `withContext(Dispatchers.IO)`; CPU-heavy work in `Dispatchers.Default`. Never block in a coroutine with `Thread.sleep` or `runBlocking`; use `delay`.
4. **Cancellation.** Never catch `CancellationException` without rethrowing it; `catch (e: Exception)` and `runCatching` around suspend calls must rethrow it. Long loops call `ensureActive()`.
5. **Timeouts** on every outbound call: `withTimeout(2.seconds) { ... }` plus the client's own timeouts{{if has "framework" "ktor"}} (`HttpTimeout` plugin){{end}}.
6. **Retries** only for idempotent operations and transient errors, with exponential backoff, jitter, and a cap.
7. **Shared state.** Prefer no shared mutable state; otherwise `Mutex`, atomics, or a single actor coroutine. `synchronized` does not suspend and blocks threads.
8. **Flow.** Cold `Flow` for streams; `flowOn(Dispatchers.IO)` for blocking producers; `catch` and `retry` operators for errors; collect within a scope that ends.
9. **Idempotency.** Endpoints that create or charge accept an idempotency key; job and webhook handlers tolerate duplicate delivery.

## Review questions

- Which scope owns this coroutine, and what cancels it?
- What happens if this runs twice at once, or the downstream call hangs?
- Which thread runs each blocking call?

## Test

Use `kotlinx-coroutines-test` (`runTest`, virtual time with `advanceTimeBy`) for timeouts and retries, and run the operation concurrently in a test to check the invariant holds.
