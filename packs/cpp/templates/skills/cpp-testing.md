---
name: cpp-testing
description: Write C++ tests in this project - unit tests with the project's test framework, boundary, error, and exception cases, fakes behind interfaces, sanitizer runs, and fuzz targets for parsers. Use when adding or fixing tests, or when a change touches parsing, ownership, concurrency, or error paths.
---

# Testing

Framework: {{if has "test" "gtest"}}GoogleTest (`TEST`, `TEST_F`, `EXPECT_*`/`ASSERT_*`, `EXPECT_THROW`){{else if has "test" "catch2"}}Catch2 (`TEST_CASE`, `SECTION`, `REQUIRE`/`CHECK`, `REQUIRE_THROWS_AS`){{else if has "test" "doctest"}}doctest (`TEST_CASE`, `SUBCASE`, `REQUIRE`/`CHECK`, `CHECK_THROWS_AS`){{else if has "test" "boost-test"}}Boost.Test (`BOOST_AUTO_TEST_CASE`, `BOOST_CHECK_*`, `BOOST_CHECK_THROW`){{else if has "test" "ctest"}}CTest test executables{{else}}none detected - ask the user which framework to add (GoogleTest or Catch2) before writing tests; do not invent one{{end}}. Put tests next to the existing ones, reuse their fixtures and helpers, and register each new test{{if has "build" "cmake"}} in CMake{{if has "test" "gtest"}} (`gtest_discover_tests`){{else if has "test" "catch2"}} (`catch_discover_tests`){{else}} (`add_test`){{end}}{{else if and (has "build" "meson") (not (has "build" "make"))}} with `test()` in Meson{{end}}.

## What to test

1. **Behavior through the public API,** not private members; if a detail needs its own test, it may belong in its own class.
2. **Boundaries:** empty strings and containers, one element, exactly the capacity, the maximum value, negative values where a signed type is accepted, and invalid UTF-8 or embedded NUL bytes in text.
3. **Every failure:** each thrown exception type (assert the type, not just "throws"), each error value, and that state is unchanged after a failed operation that promises the strong guarantee.
4. **Ownership and lifetimes:** moved-from objects stay usable for assignment and destruction; copies are independent; destroying an owner releases its resources (count them with a fake).
5. **Round trips:** serialize then parse, write then read, and compare.
6. **Regression first:** reproduce a bug with a failing test before fixing it.

## How

- One behavior per test, named for it: `ParseRejectsTrailingGarbage`.
- Tests are independent: no order dependencies, no shared mutable globals, temporary files under `std::filesystem::temp_directory_path()` with unique names, removed afterwards.
- Inject time, randomness, I/O, and network behind small interfaces or templates and pass fakes; no sleeps and no real network.
- Concurrency tests run the operation from several threads and assert the invariant; run them under ThreadSanitizer.
- Keep test code to the same standard as production code: no leaks, no undefined behavior.

## Sanitizers and fuzzing

- Run the whole suite under AddressSanitizer and UBSan; a sanitizer report is a failing test.
- Every parser of untrusted input gets a libFuzzer target:

```cpp
extern "C" int LLVMFuzzerTestOneInput(const std::uint8_t* data, std::size_t size) {
    std::string_view input(reinterpret_cast<const char*>(data), size);
    try { (void)parse_message(input); } catch (const ParseError&) {}
    return 0;
}
```

Build it with `clang++ -g -fsanitize=fuzzer,address,undefined`, run it for a few minutes, and keep every crashing input as a unit test. Only the documented exception type may be caught; anything else is a bug.

## Prove it

Break the code and confirm a test fails, then run everything:

```sh
{{if has "build" "cmake"}}cmake --build build && ctest --test-dir build --output-on-failure{{else if and (has "build" "meson") (not (has "build" "make"))}}meson test -C build{{else if has "make_target" "test"}}make test{{else if has "make_target" "check"}}make check{{else}}make{{end}}
```
