---
name: go-concurrency
description: Write correct concurrent Go in this service - goroutine lifecycles, context cancellation, channels vs mutexes, errgroup, bounded worker pools, and race-free shared state. Use when starting goroutines, sharing data between them, running work in parallel, or handling timeouts and shutdown.
---

# Concurrency

Every goroutine needs an owner, an exit condition, and a way to report errors. If you cannot say how a goroutine stops, it leaks.

## Rules

1. **Context first.** Functions that do I/O or may block take `ctx context.Context` as the first parameter and honor cancellation (`select { case <-ctx.Done(): return ctx.Err() ... }`). Never store a context in a struct.
2. **Use `errgroup`** (`golang.org/x/sync/errgroup`) for parallel work that can fail: `g, ctx := errgroup.WithContext(ctx)`, `g.SetLimit(n)` to bound concurrency, `g.Wait()` for the first error.
3. **Bound everything.** No unbounded `go f()` per request item; use a worker pool or `SetLimit`. Buffered channels have a reason for their size.
4. **Channels vs. mutexes.** Channels to transfer ownership or signal; a `sync.Mutex` to protect shared state. Keep critical sections small and never hold a lock while doing I/O.
5. **Channel ownership.** Only the sender closes a channel; receivers range over it. Use directional types (`<-chan T`, `chan<- T`) in signatures.
6. **Shared maps and counters** need a mutex, `sync.Map` (for append-mostly caches), or `atomic` types. Never read and write a plain map from two goroutines.
7. **Request-scoped work stays in the request.** Background work that must outlive the request uses `context.WithoutCancel(ctx)` and a supervised worker or queue, not a fire-and-forget goroutine.
8. **Deduplicate concurrent loads** of the same key with `singleflight`.
9. **Time.** Use `time.NewTimer`/`context.WithTimeout` and stop timers; avoid `time.After` in loops.

## Data integrity

Goroutines are not the only race: concurrent requests race in the database. Use transactions, conditional updates (`UPDATE ... WHERE version = $n`), and unique constraints for invariants.

## Test

- Run tests with the race detector: `go test -race ./...`.
- Add a test that runs the operation concurrently and asserts the invariant.
- Use `go.uber.org/goleak` (`goleak.VerifyNone(t)`) in packages that start goroutines.
