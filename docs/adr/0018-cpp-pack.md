# ADR-0018: C++ pack

- Status: accepted
- Date: 2026-11-16

## Context

ADR-0017 left C++ out of the C pack on purpose: C++ needs different advice (RAII instead of `goto out`, exceptions instead of error codes, lifetimes of views and iterators instead of raw buffer sizes), and C advice in a C++ project is wrong more often than right. C++ shares C's build tools, its lack of a dependency manifest, and its C library pitfalls, and many projects mix the two languages.

## Decision

- **Data only, a separate pack.** `packs/cpp` applies when a build compiles C++: a `CMakeLists.txt` that declares `CXX`, sets `CMAKE_CXX_STANDARD` or `cxx_std_*`, or lists `.cpp`/`.cc`/`.cxx` sources; a `meson.build` with `'cpp'`; a `Makefile` that uses `$(CXX)` or names C++ sources; `configure.ac` with `AC_PROG_CXX`; or C++ sources at the root or in `src/`. The C pack's detection already excludes C++-only builds, so a C-only build gets the C pack, a C++-only build the C++ pack, and `project(x C CXX)` both.
- **Facets.** The C pack's build facets (`build`, `make_target`, `lint`, `format`, `sanitizers`, `package_manager`, `deploy`) with the same values, plus `cxx_standard` (cxx17, cxx20, cxx23, from CMake, Meson, or `-std=`), `test` (ctest, gtest, catch2, doctest, boost-test), `framework` (qt, shown in the stack label), and C++ libraries: `http` (libcurl, cpr, boost-beast), `database` (sqlite with SQLiteCpp, postgres with libpqxx), `crypto` (openssl), and `threads` (std-thread, from `<thread>`, `<mutex>`, `<atomic>`, and friends).
- **No duplicates in a mixed project.** Hook steps, command rules, and build-hygiene checks (`no-warnings`, `no-sanitizers`, `no-static-analysis`) carry `language != "c"`, because the C pack emits the same ones; core has no cross-pack deduplication and does not need it. Source checks read `.cpp`, `.cc`, `.cxx`, `.hpp`, `.hh`, and `.hxx`, and leave plain `.h` to the C pack, so a header in a mixed project is reported once. The cost: in a C++-only project, inline code in `.h` headers is not pattern-checked (`using namespace` in headers is the exception, since it is never C).
- **Rules follow the standard the build sets.** `std::expected` appears only with C++23, `std::format` and `std::span` only from C++20; otherwise rules stay standard-neutral.
- **Skills.** Six, named `cpp-*` so a mixed project can load both packs' skills: memory safety and lifetimes, errors and exception safety, concurrency (only with `threads`), testing (framework-specific), security and build hardening, and QA of the running binary.
- **Checks.** 26: the C-library checks from the C pack with `std::` forms and `.c_str()` arguments (`gets`, unbounded copies, format strings including `fmt::runtime`/`std::vformat`, `system`/`popen`, SQL by concatenation, `rand` and `std::mt19937` for secrets, weak hashes and ciphers, `tmpnam`, `alloca`, unchecked privilege drops, world-writable modes and `perms::all`), TLS verification disabled through OpenSSL, libcurl, Boost.Asio, or cpr, plus C++-specific ones: `string_view` bound to a temporary, manual `delete`, `std::auto_ptr`, `using namespace` in headers, empty `catch` blocks, `throw new`, hand-locked mutexes, detached threads, `atoi`, `strtok`, and the three build-hygiene checks. Source checks skip docs, examples, benchmarks, and vendored directories. Line anchors use `[ \t]*`, never `\s*`, which spans blank lines and reports the line before the match.
- **Core learns C++ data:** C++ extensions join the cross-stack source files; `foo_test.cc`, `foo_unittest.cpp`, and `test_foo.c` count as test files (GoogleTest projects keep tests next to the code); `seniorkit run` allows `c++`, `g++`, and `clang++` (and the C compilers too in a mixed project); and "Qt" joins the framework names.
- **Tuned on real projects.** The checks were run on fmt, spdlog, nlohmann/json, re2, leveldb, and Catch2. None reports a security finding. Remaining findings are real but low: manual `delete` in pre-C++11-style code (capped per check in the score), detached background threads, and one `using namespace std` used for argument-dependent lookup inside a named namespace.

## Consequences

- The core gained no `if cpp` branches outside the per-language switch in `seniorkit run` and one entry in the test-file naming rule.
- Regex checks cannot follow lifetimes or types: `cpp.dangling-view` only sees a view initialized directly from an obvious temporary, and `cpp.raw-delete` also reports a `delete` inside a hand-written RAII class (confidence 0.7). clang-tidy (`bugprone-dangling-handle`, `cppcoreguidelines-owning-memory`) and the sanitizers, which the rules and skills require, cover what patterns cannot.
- The C pack had the same `^\s*` anchors in `c.setid-unchecked` and `c.world-writable`; they now use `[ \t]*` too (C pack 0.1.5), and a test pins the reported line for both packs.
- Bazel and build2 projects are not detected.
