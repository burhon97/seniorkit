---
name: cpp-errors-resources
description: Handle errors and resources in this C++ project - exceptions or error values used consistently, exception safety guarantees, noexcept, RAII cleanup, wrapping C APIs, and logging. Use when writing functions that can fail, acquire files, sockets, locks, or C handles, or report errors to callers or users.
---

# Errors and resources

In C++ cleanup belongs to destructors and failure belongs to one error model. Code is correct only if every path, including an exception thrown from the middle, leaves no leak and no half-changed state.

## Pick one error model per module

1. **Follow what the code already does:** exceptions, {{if has "cxx_standard" "cxx23"}}`std::expected<T, E>`, {{end}}`std::optional` for "no value" that is not an error, or error codes (`std::error_code`) at a C or OS boundary. Do not mix them in one API.
2. **Exceptions:** throw by value types derived from `std::exception` (`std::runtime_error`, `std::invalid_argument`, or a project type with context), catch by `const&`. Never `throw new`, never throw from a destructor, and never let an exception cross a C callback, a thread entry point, or `main` uncaught.
3. **Catch only where you can act:** add context and rethrow with `throw;`, translate at a module boundary, or report to the user. An empty `catch` is a bug; `catch (...)` is for boundaries only, and it logs.
4. **Error values** are `[[nodiscard]]`, and every caller checks them.
5. **C and OS calls:** check every return; turn `errno` into `std::system_error(errno, std::generic_category(), "open " + path)` or an `std::error_code` right away, before another call overwrites it.

## Exception safety

- **Basic guarantee** everywhere: no leaks, invariants hold. **Strong guarantee** for operations that change state users can see: build the new state aside, then commit with a non-throwing swap or move.
- Mark move constructors, move assignment, `swap`, and destructors `noexcept`; containers fall back to copying otherwise.
- `noexcept` on a function that can throw terminates the program: use it only when you mean it.

## RAII cleanup

```cpp
struct FileCloser { void operator()(std::FILE* f) const noexcept { if (f) std::fclose(f); } };
using File = std::unique_ptr<std::FILE, FileCloser>;

Config load(const std::filesystem::path& p) {
    File f{std::fopen(p.c_str(), "rb")};
    if (!f) throw std::system_error(errno, std::generic_category(), "open " + p.string());
    return parse(f.get());  // f closes on return and on throw
}
```

- Locks: `std::scoped_lock` or `std::lock_guard`, never `mu.lock()` and `mu.unlock()` by hand.
- Writes that must persist: check the result of `close`/`fclose` or the stream's state after flushing; a destructor cannot report the error.
- Child processes and descriptors: open with `O_CLOEXEC`.

## Parsing numbers

`std::from_chars(first, last, value)`: check `ec == std::errc{}` and that `ptr == last`; reject out-of-range input. `std::stoi` throws `std::invalid_argument` and `std::out_of_range` and accepts trailing garbage, so check `pos`. Never `atoi`.

## Messages and logs

- Error messages say what failed and with which input (`"cannot open " + path + ": " + ec.message()`), never secrets or raw memory.
- Log with the project's logger, or `std::cerr`; never pass user text as a `printf` format.

## Prove it

Test each failure path: a missing file, malformed input, an exception thrown from a dependency (inject it with a fake), and a failed allocation where it matters. Check that state is unchanged after a failed strong-guarantee operation, and run the tests under AddressSanitizer to show nothing leaks.
