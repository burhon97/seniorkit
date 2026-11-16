---
name: java-concurrency
description: Write correct concurrent Java in this service - thread safety of beans, executors and virtual threads, timeouts, transactions, optimistic locking, idempotency, and scheduled or async jobs. Use when running work in parallel, updating shared data, using @Async or @Scheduled, or processing messages and webhooks.
---

# Concurrency and data integrity

Framework: {{facet "framework"}}. Beans are singletons shared by every request thread, and concurrent requests race in the database.

## Thread safety

1. **Stateless beans.** Services hold only `final` injected dependencies; no mutable fields for request data. Shared caches use `ConcurrentHashMap` or the cache abstraction.
2. **No unmanaged threads.** Never `new Thread()` in request code; use an injected, bounded `ExecutorService`{{if has "framework" "spring-boot"}} or `@Async` with a configured executor{{end}}. On Java 21+, virtual threads suit blocking I/O; do not pool them, and avoid `synchronized` around blocking calls.
3. **Fan-out with limits.** `CompletableFuture` chains get an explicit executor and `orTimeout(...)`; collect failures instead of losing them.
{{- if has "web" "webflux"}}
4. **Reactive code never blocks.** No `.block()`, JDBC, or `Thread.sleep` in a pipeline; offload blocking work with `subscribeOn(Schedulers.boundedElastic())`.
{{- end}}

## Data integrity

1. **Transactions** on service methods that write (`@Transactional`); keep them short and never call remote services inside one. Self-invocation skips the proxy, so call transactional methods from another bean.
2. **No lost updates.** Replace read-modify-write with a conditional update (`UPDATE ... SET stock = stock - 1 WHERE id = ? AND stock > 0`){{if has "orm" "jpa"}}, `@Version` optimistic locking, or `@Lock(PESSIMISTIC_WRITE)`{{end}}, backed by unique constraints.
3. **Idempotency.** Create and charge endpoints accept an idempotency key; message and webhook handlers tolerate duplicate delivery.
4. **Retries** only for idempotent operations and transient errors, with backoff, jitter, and a cap.
5. **Scheduled jobs** must be safe when two instances run them at once (a database lock such as ShedLock, or a unique claim row).

## Review questions

What happens if this runs twice at once? If the remote call hangs, or succeeds after the timeout? Which invariant does the database enforce?

## Test

Add a test that runs the operation from several threads (`ExecutorService` plus a `CountDownLatch`) and asserts the invariant, plus tests for timeouts and duplicate delivery.
