---
name: c-concurrency
description: Write correct multithreaded C in this project with pthreads or C11 threads - thread lifecycles, mutexes, condition variables, atomics, reentrant functions, and race detection with ThreadSanitizer. Use when creating threads, sharing data between them, or adding locks, atomics, or signal handlers.
---

# Concurrency

A data race is undefined behavior in C, not just a wrong answer. Every shared variable needs one documented protection.

## Rules

1. **Ownership.** Every thread has an owner that joins it (`pthread_join`) or it is explicitly detached with a reason. Every thread has a way to be told to stop (a flag checked under a lock, or an atomic).
2. **One lock per piece of state,** named next to the data it guards (`/* guarded by q->mu */`). Keep critical sections short; never hold a lock across I/O, a callback, or a call that may block.
3. **Lock order.** When code takes two locks, document one global order and always follow it; otherwise it deadlocks.
4. **Condition variables** are always waited on in a loop that rechecks the predicate (`while (!ready) pthread_cond_wait(&cv, &mu);`): wake-ups can be spurious.
5. **Atomics** (`<stdatomic.h>`) for single counters and flags; use the default sequentially consistent order unless you can justify a weaker one in a comment. `volatile` is not synchronization.
6. **Reentrancy.** Use `strtok_r`, `localtime_r`, `gmtime_r`, `strerror_r`, and a per-thread or locked random source; the plain versions share hidden state.
7. **Check every pthread return value;** they return the error code instead of setting `errno`.
8. **Signals.** A handler only sets a `volatile sig_atomic_t` flag or writes to a self-pipe; it calls only async-signal-safe functions (no `printf`, `malloc`, or locks). Prefer `signalfd` or `sigwait` in a dedicated thread.
9. **Fork in a threaded program** only to `exec` right away; between them call only async-signal-safe functions.

## Test

- Build with ThreadSanitizer (`-fsanitize=thread -g`, not together with ASan) and run the tests; any report is a failure.
- Add a stress test that runs the operation from several threads in a loop and checks the invariant at the end.
- Review: for each shared variable, name the lock or atomic that protects it; if you cannot, it is a race.
