---
name: c-memory-safety
description: Write and review memory-safe C in this project - buffer sizes, string handling, integer overflow in sizes, ownership and lifetimes, use-after-free, and undefined behavior, verified with AddressSanitizer and UBSan. Use when writing or reviewing code that allocates, copies, indexes, parses, or does pointer arithmetic.
---

# Memory safety

Most C vulnerabilities are memory bugs. Every pointer has a size, an owner, and a lifetime; if you cannot name all three, the code is not done.

## Rules

1. **Buffers travel with their size.** Functions take `(char *buf, size_t len)` or a struct holding both. Check the length before every copy, index, and pointer increment; `len` counts bytes, not elements, unless the name says so.
2. **Strings.** `snprintf(dst, sizeof dst, "%s", src)` and check the return (`>= sizeof dst` means truncated). `fgets` for lines. Never `gets`, `strcpy`, `strcat`, `sprintf`, or `%s` in `scanf` without a width. `strncpy` does not NUL-terminate; avoid it.
3. **Sizes are `size_t`.** Check before arithmetic: `if (n > SIZE_MAX / sizeof *p) return NULL;`. Allocate arrays with `calloc(n, sizeof *p)` or `reallocarray`; never `malloc(n * size)` unchecked. Mixing signed and unsigned in comparisons is a bug.
4. **Allocation.** Check every `malloc`/`calloc`/`realloc` for NULL. `realloc` into a temporary, so the old block is not leaked on failure: `tmp = realloc(p, n); if (!tmp) goto fail; p = tmp;`.
5. **Ownership.** Document in the header who frees a returned pointer. One `foo_new` pairs with one `foo_free`, which accepts NULL. Set pointers to NULL after freeing when they stay reachable.
6. **Lifetimes.** Never return a pointer to a local, keep a pointer into a buffer that may `realloc`, or use an object after `free`. Copy data that must outlive its source.
7. **Initialize everything.** Zero structs at declaration (`struct foo f = {0};`); never read uninitialized memory or padding sent over the wire.
8. **Undefined behavior** is a bug even when tests pass: signed overflow, shifts past the width, out-of-bounds pointers, misaligned access, strict-aliasing casts (use `memcpy`), and modifying a string literal.
9. **Stack.** No `alloca` and no variable-length arrays sized by input; large buffers go on the heap.
10. **Secrets.** Wipe keys and passwords with `explicit_bzero` (or `memset_s`) before freeing; a plain `memset` can be optimized away.

## Review questions

- What happens with a zero length, the maximum length, and length + 1?
- Which path frees this, and does every error path free it exactly once?
- Can any size computation overflow before the check?

## Prove it

Build and run the tests with the sanitizers on:

```sh
{{if has "build" "cmake"}}cmake -S . -B build-asan -DCMAKE_BUILD_TYPE=Debug -DCMAKE_C_FLAGS="-fsanitize=address,undefined -fno-omit-frame-pointer"
cmake --build build-asan && ctest --test-dir build-asan --output-on-failure{{else if and (has "build" "meson") (not (has "build" "make"))}}meson setup build-asan -Db_sanitize=address,undefined && meson test -C build-asan{{else}}make clean && make CFLAGS="-g -fsanitize=address,undefined -fno-omit-frame-pointer" LDFLAGS="-fsanitize=address,undefined"{{if has "make_target" "test"}} test{{else if has "make_target" "check"}} check{{end}}{{end}}
```

Any sanitizer report is a failure to fix, not to suppress. Run Valgrind (`valgrind --leak-check=full --error-exitcode=1`) where sanitizers are unavailable.
