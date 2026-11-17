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

{{if has "compiler" "forbid-unsafe"}}This project forbids `unsafe_code`. Do not add `unsafe`; find a safe API or a well-reviewed crate instead, and ask before relaxing the lint.{{else}}Avoid it. When it is truly needed (FFI, a measured hot path, a data structure std cannot express):

1. Keep it in one small module behind a safe API, so soundness is checked in one place. Deny `unsafe_code` everywhere else.
2. Write `// SAFETY:` above every `unsafe` block explaining why each precondition holds; write `# Safety` docs on every `unsafe fn` listing the caller's obligations. Enable `clippy::undocumented_unsafe_blocks` and `unsafe_op_in_unsafe_fn`.
3. Never create a `&mut` that aliases another reference, read uninitialized memory (use `MaybeUninit`), `transmute` between types with different layout, or assume a layout without `#[repr(C)]`.
4. `unsafe impl Send`/`Sync` needs proof that every field is thread-safe; write that proof down.
5. Run `cargo +nightly miri test` on the unsafe module and fuzz parsers (`cargo fuzz`).{{end}}

## FFI

- Bindings with `bindgen` (or `cxx` for C++); wrap them in a safe module. Check every returned pointer for null, convert strings with `CStr`/`CString`, and never let a panic unwind across `extern "C"` (use `catch_unwind` or `extern "C-unwind"` deliberately).
- Free memory with the allocator that allocated it; document ownership of every pointer passed across.

## Review

Ask of each change: can this panic on input? Does any clone exist only to satisfy the borrow checker? Is every `unsafe` block small, commented, and tested under Miri?
