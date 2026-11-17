---
name: cpp-concurrency
description: Write correct multithreaded C++ in this project - std::jthread and stop tokens, mutexes with scoped locks, condition variables, atomics and memory order, futures, lifetimes of captured data, and race detection with ThreadSanitizer. Use when creating threads or tasks, sharing data between them, or adding locks, atomics, or callbacks that run on another thread.
---

# Concurrency

A data race is undefined behavior in C++, not just a wrong answer. Every shared object needs one documented protection, and every thread needs an owner.

## Rules

1. **Own every thread.** Prefer `std::jthread` with a `std::stop_token`; it joins in its destructor. A plain `std::thread` is joined on every path. Never `detach()` a thread that touches shared or captured data.
2. **One mutex per piece of state,** declared next to the data it guards (`// guarded by mu_`). Lock with `std::scoped_lock`; `std::unique_lock` only for condition variables or deferred locking. Never call `lock()`/`unlock()` by hand.
3. **Short critical sections.** Never hold a lock across I/O, a callback, a user-supplied function, or a call that may block or take another lock.
4. **Several locks:** take them together with `std::scoped_lock lock(a, b);`, or document one global order and always follow it.
5. **Condition variables** wait with a predicate: `cv.wait(lock, [&] { return ready; });`, or `std::condition_variable_any` with a stop token. Change the predicate under the same mutex before notifying.
6. **Atomics** (`std::atomic<T>`) for single counters and flags; keep the default `seq_cst` order unless you justify a weaker one in a comment. `volatile` is not synchronization. Compound updates on two atomics are not atomic together; use a mutex.
7. **Lifetimes across threads.** A task captures by value or holds a `std::shared_ptr`; never `[&]` or a raw `this` that may be destroyed before the task runs. Join or cancel workers before destroying what they use (members are destroyed in reverse order: declare the thread last).
8. **Futures.** A `std::future` from `std::async` blocks in its destructor; keep it. Exceptions in a task travel through the future; call `get()` to observe them. An exception escaping a thread function calls `std::terminate`.
9. **Static and shared data:** function-local statics are initialized thread-safely; `std::call_once` for other one-time setup. `std::shared_ptr`'s count is atomic, the object it points to is not.
10. **Non-reentrant calls:** no `strtok`, `localtime`, `rand`, or `std::getenv` while another thread calls `setenv`; use `localtime_r`, a per-thread RNG, and parse the environment once at startup.

## Test

- Build with ThreadSanitizer (`-fsanitize=thread -g`, not together with ASan) and run the tests; any report is a failure.
- Add a stress test that runs the operation from several threads in a loop and checks the invariant at the end; run it many times (`ctest --repeat until-fail:50`).
- Review: for each shared object, name the mutex or atomic that protects it and the code that joins each thread; if you cannot, it is a bug.
