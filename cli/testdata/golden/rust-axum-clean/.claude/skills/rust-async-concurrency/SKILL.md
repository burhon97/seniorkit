---
name: rust-async-concurrency
description: Write correct concurrent and async Rust in this project - Send and Sync, Arc and locks, channels, spawning and cancelling tasks, timeouts, backpressure, blocking work, and graceful shutdown. Use when writing or reviewing async functions, tasks, threads, shared state, or anything that runs in parallel.
---

# Async and concurrency

Runtime: Tokio.

## Rules

1. **Never block the executor.** No `std::thread::sleep`, `std::fs` on large files, blocking HTTP clients, synchronous database drivers, or CPU work over ~100 µs inside `async fn`. Use the async equivalents (`tokio::time::sleep`, `tokio::fs`), or move the work to `tokio::task::spawn_blocking` (CPU-bound batches to `rayon`).
2. **Locks:** `std::sync::Mutex` is fine for short critical sections with no `.await` inside; never hold its guard across `.await` (Clippy: `await_holding_lock`). Use `tokio::sync::Mutex` only when the guard must live across an await. Prefer message passing or `RwLock` for read-heavy data; keep lock order consistent to avoid deadlocks.
3. **Shared state:** `Arc<T>` for shared ownership, atomics for counters and flags, `OnceLock`/`LazyLock` for lazy globals. Never `static mut`.
4. **Spawned tasks are owned.** Keep the `JoinHandle` or put tasks in a `JoinSet`, await them on shutdown, and handle `JoinError` (a panic in the task). Fire-and-forget only for work that may be lost.
5. **Cancellation:** a future can be dropped at any `.await`. Keep state consistent across await points (no half-updated structs), and make `select!` branches cancel-safe. Propagate shutdown with `tokio_util::sync::CancellationToken`.
6. **Timeouts everywhere** on network and database calls (`tokio::time::timeout` or client settings). An await with no timeout can hang forever.
7. **Backpressure:** bounded channels (`mpsc::channel(n)`), a `Semaphore` to cap concurrent work, and `buffer_unordered(n)` for streams; never an unbounded queue fed by input.
8. **Send bounds:** a future spawned on a multi-threaded runtime must be `Send`; hold `Rc`, `RefCell` borrows, and non-`Send` guards only between awaits, or drop them before the next `.await`.
9. **Graceful shutdown:** on SIGTERM/Ctrl-C, stop accepting work, finish in-flight requests with a deadline (`axum::serve(..).with_graceful_shutdown(signal)`), flush logs, and close pools.

## Threads

`std::thread::scope` for borrowing data into threads; `rayon` for parallel iterators. Channels (`std::sync::mpsc`, `crossbeam-channel`) over shared mutable state.

## Tests

`#[tokio::test]` (and `flavor = "multi_thread"` to catch `Send` and ordering issues); `tokio::time::pause()` and `advance()` to test timeouts without sleeping. Use `loom` for lock-free code. Run tests repeatedly (`cargo test -- --test-threads=1` and the default) to surface order dependence.

## Review

For every `.await`: what if it never completes, and what if the future is dropped here? For every lock: is it held across an await, and can two locks be taken in opposite orders?
