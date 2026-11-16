---
name: c-testing
description: Write C tests in this project - unit tests with the project's test framework, error-path and boundary cases, sanitizer runs, and fuzz targets for parsers. Use when adding or fixing tests, or when a change touches parsing, memory handling, or error paths.
---

# Testing

Runner: {{if has "test" "unity"}}Unity{{else if has "test" "cmocka"}}cmocka{{else if has "test" "check"}}Check{{else if has "test" "criterion"}}Criterion{{else if has "test" "ctest"}}CTest test executables{{else}}none detected - ask the user which framework to add before writing tests; do not invent one{{end}}. Put tests next to the existing ones (usually `tests/`), reuse their helpers, and register each new test{{if has "build" "cmake"}} with `add_test` in CMake{{else if and (has "build" "meson") (not (has "build" "make"))}} with `test()` in Meson{{end}}.

## What to test

1. **Behavior through the public header,** not static internals; if a static function needs its own test, it may belong in its own module.
2. **Boundaries for every buffer and number:** NULL, empty, length 0, exactly the capacity, capacity + 1, the maximum value, and negative values where a signed type is accepted.
3. **Every error return:** missing file, malformed input, allocation failure (wrap `malloc` in tests or use a failing allocator hook), short reads. Assert the error code and that outputs are untouched.
4. **Round trips:** encode then decode, write then read, and compare.
5. **Regression first:** reproduce a bug with a failing test before fixing it.

## How

- One behavior per test function, named for it: `test_parse_rejects_trailing_garbage`.
- Tests are independent: no order dependencies, no shared mutable globals, temporary files from `mkstemp`, cleaned up afterwards.
- No sleeps and no real network; inject time and I/O through function pointers or small interfaces.
- Free everything a test allocates, so the leak checker stays quiet and real leaks stand out.

## Sanitizers and fuzzing

- Run the whole suite under AddressSanitizer and UBSan; a sanitizer report is a failing test.
- Every parser of untrusted input gets a libFuzzer target:

```c
int LLVMFuzzerTestOneInput(const uint8_t *data, size_t size) {
    struct msg m;
    if (msg_parse(data, size, &m) == 0) msg_free(&m);
    return 0;
}
```

Build it with `clang -g -fsanitize=fuzzer,address,undefined`, run it for a few minutes, and keep every crashing input as a unit test.

## Prove it

Break the code and confirm a test fails, then run everything:

```sh
{{if has "build" "cmake"}}cmake --build build && ctest --test-dir build --output-on-failure{{else if and (has "build" "meson") (not (has "build" "make"))}}meson test -C build{{else if has "make_target" "test"}}make test{{else if has "make_target" "check"}}make check{{else}}make{{end}}
```
