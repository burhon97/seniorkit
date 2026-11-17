---
name: cpp-memory-safety
description: Write and review memory-safe C++ in this project - RAII ownership, smart pointers, lifetimes of references, views, and iterators, bounds, integer conversions, and undefined behavior, verified with AddressSanitizer and UBSan. Use when writing or reviewing code that allocates, owns, stores references or views, indexes, casts, or interoperates with C APIs.
---

# Memory safety

Modern C++ removes most manual memory bugs, but not lifetime bugs: a reference, pointer, iterator, or view that outlives its object is a use-after-free. Every object has one owner and every non-owning handle has a lifetime you can name.

## Ownership

1. **RAII for everything:** memory, files, sockets, locks, and C handles. Wrap a C resource in `std::unique_ptr` with a deleter (`std::unique_ptr<FILE, decltype(&std::fclose)>`) or a small class; never pair `fopen`/`fclose` by hand.
2. **`std::make_unique` by default;** `std::shared_ptr` only when ownership is truly shared (say why in a comment), and break cycles with `std::weak_ptr`. No owning raw pointers; a raw pointer or reference means "borrowed".
3. **Rule of zero.** Let members manage themselves. A class that owns a resource defines or deletes copy, move, and destructor together; moves and the destructor are `noexcept`.
4. **Moved-from objects** are valid but unspecified: only assign to them or destroy them.

## Lifetimes

1. **Views do not own.** `std::string_view` and `std::span` must not outlive the string or container: never bind one to a temporary (`std::string_view v = make_name();`), never return one to a local, and never store one in a member without documenting who keeps the data alive.
2. **Iterator, pointer, and reference invalidation:** `push_back`, `insert`, `erase`, `resize`, and `reserve` on a vector (and rehashing an unordered container) invalidate them. Re-fetch after mutation; erase with the returned iterator or `std::erase_if`.
3. **Lambdas** that run later (threads, callbacks, coroutines, `std::async`) capture by value or `shared_from_this`, never `[&]` or a raw `this` that may be destroyed first.
4. **Never return a reference to a local or to a temporary,** and beware `const auto& x = f().member;` when `f()` returns by value.

## Bounds and conversions

1. Index from untrusted data with `.at()` or check against `.size()` first; prefer range-`for` and algorithms over index loops.
2. `std::size_t` for sizes; brace-initialize to catch narrowing; check `a + b` and `a * b` on sizes before allocating. Never compare signed with unsigned (`std::cmp_less` in C++20).
3. No C-style casts. `static_cast` for conversions; `std::bit_cast` or `std::memcpy` for type punning, never `reinterpret_cast` between unrelated types.
4. Initialize every member (default member initializers) and every local.

## C interop

When you must call a C API with a buffer, pass `data()` and `size()` together, check the returned length, and wrap the result in a `std::string` or container immediately. Never use `strcpy`, `sprintf`, or `gets`.

## Review questions

- Who owns this object, and which line destroys it on the error and exception paths?
- What does this reference, view, or iterator point to, and can it be destroyed or moved first?
- What happens with an empty input, the maximum size, and size + 1?

## Prove it

```sh
{{if has "build" "cmake"}}cmake -S . -B build-asan -DCMAKE_BUILD_TYPE=Debug -DCMAKE_CXX_FLAGS="-fsanitize=address,undefined -fno-omit-frame-pointer"
cmake --build build-asan && ctest --test-dir build-asan --output-on-failure{{else if and (has "build" "meson") (not (has "build" "make"))}}meson setup build-asan -Db_sanitize=address,undefined && meson test -C build-asan{{else}}make clean && make CXXFLAGS="-g -fsanitize=address,undefined -fno-omit-frame-pointer" LDFLAGS="-fsanitize=address,undefined"{{if has "make_target" "test"}} test{{else if has "make_target" "check"}} check{{end}}{{end}}
```

Any sanitizer report is a failure to fix, not to suppress. Add `-D_GLIBCXX_ASSERTIONS` (libstdc++) or `-D_LIBCPP_HARDENING_MODE=_LIBCPP_HARDENING_MODE_EXTENSIVE` (libc++) to the debug build so out-of-range `operator[]` aborts.
