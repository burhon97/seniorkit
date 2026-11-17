---
name: csharp-async-concurrency
description: Write correct async and concurrent C# in this project - async all the way, cancellation tokens, no sync-over-async, safe parallelism, locks and concurrent collections, channels, background services, and thread-safe lifetimes. Use when adding async methods, background work, parallel processing, caches, or shared state.
---

# Async and concurrency

Async code that blocks, or shared state without one clear guard, fails only under load. Every task needs an owner, and every shared object needs one documented protection.

## Async rules

1. **Async all the way.** A method that awaits returns `Task`/`Task<T>` (or `ValueTask` on hot paths) and is named `...Async`. Never `.Result`, `.Wait()`, or `GetAwaiter().GetResult()`; make the caller async instead.
2. **No `async void`** except UI event handlers; an exception in one crashes the process. Fire-and-forget work goes to a background service or queue, never `_ = DoAsync();` in a request.
3. **Cancellation.** Take a `CancellationToken` as the last parameter and pass it to every async call (`HttpContext.RequestAborted` arrives through the endpoint). Use `CancellationTokenSource.CreateLinkedTokenSource` plus `CancelAfter` for timeouts.
4. **Libraries** use `ConfigureAwait(false)`; app code does not need it.
5. **Timeouts and delays:** `await Task.Delay(d, ct)`, `Task.WaitAsync(timeout, ct)`, never `Thread.Sleep`.
6. **Parallel I/O:** `await Task.WhenAll(tasks)` for a bounded set; `Parallel.ForEachAsync(items, new ParallelOptions { MaxDegreeOfParallelism = n, CancellationToken = ct }, ...)` for many. Never start unbounded tasks per item.
7. **CPU-bound work** in a server stays on the request thread; `Task.Run` there only moves work around. Use it to keep a UI thread free.

## Shared state

1. **Prefer no sharing:** immutable records, `ImmutableArray`/`FrozenDictionary` for read-mostly data, and passing data instead of storing it.
2. **Locks:** a private `readonly Lock _gate = new();` (.NET 9+) or `object`, held briefly; never `lock (this)`, a type, or a string. Never `await` inside `lock`; use `SemaphoreSlim(1, 1)` with `WaitAsync(ct)` and release in `finally`.
3. **Concurrent collections** (`ConcurrentDictionary`, `ConcurrentQueue`) for shared maps and queues; remember that `GetOrAdd`'s factory may run more than once.
4. **Atomics:** `Interlocked.Increment`/`CompareExchange` for counters and flags; a `volatile` field is not enough for compound updates.
5. **Producer and consumer:** `System.Threading.Channels` with a bounded channel (`Channel.CreateBounded<T>(capacity)`) so a slow consumer applies backpressure.
6. **Lazy initialization:** `Lazy<T>` (thread-safe by default) or `LazyInitializer`; static constructors run once.

## Lifetimes and background work

- Singletons and hosted services are used by many threads at once: no per-request state in fields, and no scoped services captured. Create a scope per unit of work with `IServiceScopeFactory`{{if has "orm" "efcore"}}, or use `IDbContextFactory<T>`{{end}}.
- A `BackgroundService` loops on `while (!stoppingToken.IsCancellationRequested)`, uses `PeriodicTimer` for schedules, catches and logs exceptions per iteration (an escaped exception stops the host), and finishes its work when the token fires.
- Dispose `CancellationTokenSource`, timers, and semaphores you create.

## Test

- Test cancellation (a cancelled token ends the operation with `OperationCanceledException`) and timeouts with `FakeTimeProvider`, not sleeps.
- Stress shared state: run the operation from many tasks (`Task.WhenAll(Enumerable.Range(0, 100).Select(...))`) and assert the invariant.
- Review: for each shared field, name the lock or concurrent type that guards it, and for each task, the code that awaits or cancels it; if you cannot, it is a bug.
