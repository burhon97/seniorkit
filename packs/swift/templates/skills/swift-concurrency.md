---
name: swift-concurrency
description: Write correct concurrent Swift on the server - structured concurrency, actors and Sendable, event loops, cancellation, timeouts, and background work. Use when code runs in parallel, shares state, calls other services, or runs jobs.
---

# Concurrency on the server

{{if has "swift_mode" "v6"}}The package is in Swift 6 mode: data races are compile errors, so fix isolation rather than silencing it.{{else}}Turn on strict concurrency checking (`swiftSettings: [.enableUpcomingFeature("StrictConcurrency")]`, or Swift 6 mode) for new code.{{end}}

## Rules

1. **Structured concurrency.** Run parallel work with `async let` or `withThrowingTaskGroup`; a failure cancels the rest. Avoid unstructured `Task { }` in handlers; it outlives the request and loses errors.
2. **Never block an event loop:** no `.wait()`, `Thread.sleep`, `DispatchSemaphore`, or synchronous file and network I/O in handlers. Use `async` APIs, `NIOFileSystem`, and `try await Task.sleep(for:)`.
3. **Shared state** lives in an `actor`, a `Mutex` from the Synchronization module, or the database; types crossing tasks are `Sendable`. `@unchecked Sendable` needs a comment naming the lock.
4. **Cancellation:** long loops check `try Task.checkCancellation()`; clean up with `defer` or `withTaskCancellationHandler`.
5. **Timeouts** on every outbound call (`HTTPClient` request timeouts, or a task group racing `Task.sleep`); a hung dependency must not hang the request.
6. **Retries** only for idempotent operations and transient errors, with exponential backoff, jitter, and a cap.
7. **Background work** goes to a job queue ({{if has "framework" "vapor"}}Vapor Queues{{else}}the project's queue or a service in the ServiceGroup{{end}}) that survives restarts and retries; jobs tolerate duplicate delivery.
8. **Shutdown:** services stop accepting work, finish in-flight jobs, and close connections when the application shuts down.

## Review questions

- What happens if this runs twice at once, or the downstream call hangs?
- Which actor or lock protects each piece of shared state?
- What cancels this task?

## Test

Test async code with `async` tests; run the operation concurrently in a task group and assert the invariant holds; inject clocks for timeouts.
