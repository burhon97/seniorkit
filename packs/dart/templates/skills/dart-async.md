---
name: dart-async
description: Write correct asynchronous Dart - Futures and Streams, error handling, cancellation, timeouts, isolates for CPU work, and concurrency on the server. Use when code awaits, streams data, runs in parallel, calls other services, or does heavy computation.
---

# Async and concurrency

Dart runs your code on one thread per isolate; every `await` lets other requests run. Unawaited futures and unhandled stream errors are bugs.

## Rules

1. **Await or mark.** Every Future is awaited, returned, or wrapped in `unawaited(...)` on purpose; turn on the `unawaited_futures` and `discarded_futures` lints.
2. **Parallel work** with `Future.wait([...])` (or records: `final (a, b) = await (f1, f2).wait;`); bound concurrency for large batches.
3. **Timeouts** on every outbound call (`.timeout(const Duration(seconds: 5))` plus the client's own timeouts).
4. **Errors:** `try`/`catch` around awaits with `on SpecificException`; never `catch (_) {}`; keep the stack trace when rethrowing (`Error.throwWithStackTrace`).
5. **Streams:** listen with `onError`, cancel subscriptions when done, and close `StreamController`s you create.
6. **Isolates** for CPU-heavy work (`Isolate.run(() => parse(bytes))`), so one request or frame does not block the rest.
7. **Shared state** across requests is a bug unless it is read-only or behind a single owner; per-request state stays in the request.
8. **Retries** only for idempotent operations, with backoff and a cap; jobs and webhooks tolerate duplicates.

## Review questions

- What happens if this Future fails, or never completes?
- What cancels this subscription or timer?
- Which state is shared between requests?

## Test

Use `fakeAsync` (package:fake_async) for timeouts and retries, and run operations concurrently with `Future.wait` in tests to check invariants.
