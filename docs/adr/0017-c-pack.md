# ADR-0017: C pack

- Status: accepted
- Date: 2026-11-16

## Context

C is where an AI assistant's mistakes cost the most: one unchecked length is a memory-corruption bug, and the compiler accepts it silently. ADR-0002 promised that a new stack is a pack. C has no single manifest: projects build with CMake, Make, Meson, or Autotools, dependencies come from the system, Conan, or vcpkg, and a `Makefile` alone says nothing about the language (many repositories use one as a task runner).

## Decision

- **Data only, no new template helper.** The pack applies when a build compiles C: a `CMakeLists.txt` or `meson.build` that declares C or lists `.c` sources, a `Makefile` that uses `$(CC)` or names `.c` files, or `configure.ac` with `AC_PROG_CC`. A layout like Redis, whose root `Makefile` delegates to `src/Makefile`, matches through `src/Makefile` or `.c` files at the root or in `src/`. A C++-only build (`project(x CXX)`, `.cpp` sources) and a task-runner `Makefile` do not match. Commands differ only by build tool, so rules and verify entries choose them with `when` conditions rather than a helper like `jvm`.
- **Facets.** `build` (cmake, make, meson, autotools), `make_target` (test, check), `test` (ctest, unity, cmocka, check, criterion), `lint` (clang-tidy, cppcheck), `format` (clang-format), `sanitizers` (asan, ubsan), `package_manager` (conan, vcpkg), `crypto` (openssl), `http` (libcurl), `database` (sqlite, postgres), `threads` (pthreads), `deploy`. Library facets come from `#include` lines, since C has no dependency manifest to read.
- **One build tool's commands.** When a project has several builds, CLAUDE.md names one: CMake, then Make (a committed Makefile runs without `./configure`), then Meson, then Autotools (`autoreconf -fi && ./configure && make`). Make wins over Meson because Make-first projects (git) add Meson as an alternative more often than the reverse.
- **Always a backend role.** Every C project gets the dev, reviewer, security, test, and QA agents (`roles.backend: ""`): C code is systems or server code, and the memory-safety skill matters most when there is no framework to detect.
- **Verify.** CMake projects configure into `build/` (cheap after the first run), build, and run CTest. A Makefile runs only without CMake, since a Makefile next to `CMakeLists.txt` is usually a wrapper; `make test` or `make check` runs when the target exists. Meson and Autotools get commands in CLAUDE.md but no hook step, because the hook should not guess a configure step that creates files. cppcheck runs when the build mentions it. There is no dependency audit: C has no lockfile or offline advisory database to check.
- **Core learns C data, not C logic:** `**/*.c` and `**/*.h` join the cross-stack source files, `getenv(` the environment reads, `CMakeLists.txt` and `meson.build` the package markers (a root CMake or Meson build keeps its subdirectories as one package), `seniorkit run` allows the compilers and build tools, and the tool installer knows CMake, make, and cppcheck.
- **Checks.** 21 pattern checks: `gets`, unbounded `strcpy`/`strcat`/`sprintf`, non-literal format strings, `system`/`popen`/`sh -c`, `scanf("%s")`, SQL built from strings (SQLite, libpq, MySQL), `rand` for secrets and time seeds, MD5/SHA-1, DES/RC4/ECB, disabled TLS verification (OpenSSL, libcurl), `tmpnam`/`mktemp`, `alloca`, unchecked size multiplication in `malloc`/`realloc`, ignored `setuid`/`setgid` results, world-writable modes and `umask(0)`, `chroot` without `chdir("/")`, `atoi`, `strtok`, and builds without warnings, sanitizers, or static analysis. Heuristics have a confidence below 1. Source checks skip `docs/`, `examples/`, `contrib/`, and vendored directories (`deps/`, `third_party/`, `external/`): sample programs and third-party code are not the project's code.
- **Tuned on real projects.** The checks were run on curl, git, Redis, jq, libuv, zstd, cJSON, and fribidi (and fmt, C++, which must not match) and adjusted until the remaining findings were real: format checks ignore `__VA_ARGS__` and all-caps macro constants, `umask(0)` counts only as a bare statement (not the read-and-restore idiom), a privilege drop inside an `if` counts as checked, a `cond ? SSL_VERIFY_NONE : SSL_VERIFY_PEER` option is not reported, and `srand(time(NULL))` alone is not a finding.

## Consequences

- The core gained no `if c` branches outside the existing per-language switch in `seniorkit run`.
- Regex checks cannot follow data flow: `strcpy` into a buffer that is provably large enough is still reported (confidence 0.7), and a format string passed through a variable named like a literal is missed. clang-tidy and the sanitizers, which the rules and skills require, cover what patterns cannot.
- Files are read only up to 64 KB, so targets in a very large Makefile (git's is 131 KB) are not detected and the hook runs plain `make`.
- The CMake verify step writes `build/`; projects are expected to ignore it, as nearly all do.
- C++ is not covered; a C++ pack can reuse the detection approach, the build facets, and most of the build-hygiene checks.
