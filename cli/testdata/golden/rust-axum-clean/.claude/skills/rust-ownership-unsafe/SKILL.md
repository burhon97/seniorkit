---
name: rust-ownership-unsafe
description: Write idiomatic, sound Rust in this project - ownership and borrowing in APIs, lifetimes, avoiding needless clones, panics and integer overflow, and unsafe code with documented invariants, FFI, and Miri. Use when designing types and function signatures, fixing borrow checker errors, or writing or reviewing unsafe or FFI code.
---

# Ownership, panics, and unsafe

## Ownership in APIs

1. **Parameters borrow:** `&str` over `&String`, `&[T]` over `&Vec<T>`, `impl AsRef<Path>` for paths; take ownership (`String`, `Vec<T>`) only when the function stores the value. Return owned values.
2. **Fix borrow errors by restructuring,** not by cloning: shorten borrows with a block, split a struct borrow into fields, collect ids first and mutate after, or use `std::mem::take`. Clone only when two owners really need the data; `Arc` for shared read-only data across threads.
3. **Interior mutability** (`RefCell`, `Mutex`) is a last resort and stays private to a type; prefer passing `&mut`.
4. **Lifetimes:** let elision work; name a lifetime only when an output borrows from one of several inputs. A struct holding references is usually a sign it should own its data.
5. **Iterators** over index loops: `iter().map().filter().collect()`; `get(i)` instead of `[i]` when `i` can be out of range.

## Panics and arithmetic

- `unwrap()`, `expect()`, `[i]`, `/ 0`, `RefCell::borrow_mut` and `.lock().unwrap()` panic. On any path input can reach, return an error instead. `expect("reason")` only for invariants the code guarantees, with the reason.
- Integer overflow panics in debug and wraps in release. For sizes, lengths, money, and anything from input, use `checked_add`/`checked_mul` (or `saturating_*` when clamping is correct), and `try_from` instead of `as` for narrowing casts.
- A panic in a spawned task or thread is not a crash of the program; handle `JoinError` and `thread::Result`.

## unsafe

This project forbids `unsafe_code`. Do not add `unsafe`; find a safe API or a well-reviewed crate instead, and ask before relaxing the lint.

## FFI

- Bindings with `bindgen` (or `cxx` for C++); wrap them in a safe module. Check every returned pointer for null, convert strings with `CStr`/`CString`, and never let a panic unwind across `extern "C"` (use `catch_unwind` or `extern "C-unwind"` deliberately).
- Free memory with the allocator that allocated it; document ownership of every pointer passed across.

## Review

Ask of each change: can this panic on input? Does any clone exist only to satisfy the borrow checker? Is every `unsafe` block small, commented, and tested under Miri?
