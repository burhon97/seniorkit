---
name: c-qa
description: QA-test this C program as a user and an attacker would - build it with sanitizers, run the real binary on valid, malformed, huge, and hostile input, check exit codes, messages, files, and resource use, and fuzz the input parsers. Use when QA-testing a feature or the whole program before a release.
---

# C program QA

## Build for testing

```sh
{{if has "build" "cmake"}}cmake -S . -B build-qa -DCMAKE_BUILD_TYPE=Debug -DCMAKE_C_FLAGS="-fsanitize=address,undefined -fno-omit-frame-pointer -g"
cmake --build build-qa{{else if and (has "build" "meson") (not (has "build" "make"))}}meson setup build-qa -Db_sanitize=address,undefined && meson compile -C build-qa{{else}}make clean && make CFLAGS="-g -fsanitize=address,undefined -fno-omit-frame-pointer" LDFLAGS="-fsanitize=address,undefined"{{end}}
```

Find the binaries or the library entry points in the build output and the README. Work in a temporary directory with copies of any input files; never point the program at real user data or production services. If it is a server, start it on a free local port in the background and stop it when you finish.

## Input matrix

Run the program for each case and record the exit code, stdout, stderr, and any files it writes:

| Case | Expect |
| --- | --- |
| Documented valid input and options | Correct output, exit 0 |
| No arguments, unknown option, missing value | Usage message, non-zero exit, no crash |
| Empty file, empty line, missing file, directory instead of file | Clear error naming the input, non-zero exit |
| Very long argument, line, or field (1 MB) | Rejected or handled, never a sanitizer report |
| Binary garbage, invalid UTF-8, embedded NUL bytes | Rejected cleanly |
| Numbers: 0, -1, max, max + 1, `1e999`, `12abc` | Range errors reported, no wraparound |
| `%s%n%x` and `$(id)` or `; id` in every text input | Printed literally, never interpreted |
| `../../etc/passwd` and symlinks as file names | Refused or kept inside the expected directory |
| Read-only output path, full disk (`/dev/full`) | Error reported, non-zero exit, no partial garbage |
| Interrupted with Ctrl-C or `SIGTERM` | Exits cleanly, temporary files removed |

## Also check

- Any AddressSanitizer, UBSan, or leak report is a bug: record the full report.
- Files it creates have the expected permissions (`ls -l`), and no temporary files are left behind.
- Memory and descriptors stay flat over a long or repeated run (`ls /proc/<pid>/fd` or `lsof -p <pid>`).
- Fuzz each input parser for a few minutes if a fuzz target exists (or ask the developers for one).
- Run the existing suite: `{{if has "build" "cmake"}}ctest --test-dir build-qa --output-on-failure{{else if and (has "build" "meson") (not (has "build" "make"))}}meson test -C build-qa{{else if has "make_target" "test"}}make test{{else if has "make_target" "check"}}make check{{else}}make{{end}}`.

## Evidence

For each bug, record the exact command and input (attach the input file), the exit code, the output, and the sanitizer report if any.
