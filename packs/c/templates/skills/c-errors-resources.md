---
name: c-errors-resources
description: Handle errors and resources in this C project - checked return values, error codes, errno, single-exit cleanup with goto, file descriptors, and logging. Use when writing functions that can fail, acquire memory, files, sockets, or locks, or report errors to callers or users.
---

# Errors and resources

C has no exceptions and no destructors: every failure must be checked and every resource released by hand, on every path.

## Error contract

1. **Pick one convention per module and document it in the header:** `int` return (0 on success, a negative error code or `-1` with `errno` set), or a pointer (NULL on failure). Outputs go through pointer parameters and stay untouched on failure.
2. **Check every call that can fail:** allocation, `open`/`read`/`write` (short reads and writes are normal; loop), `close`, `fclose` (it reports write errors), `pthread_*`, `snprintf` truncation, and parsing.
3. **`errno`** is only meaningful right after a failing call; save it (`int err = errno;`) before calling anything else, including logging. Retry on `EINTR` where the call allows it.
4. **Parse numbers** with `strtol`/`strtoul`: set `errno = 0`, check `errno`, that the end pointer moved and reached the end, and the range. Never `atoi`.
5. **Do not abort in a library.** Libraries return errors; only `main` and clearly fatal invariants (`assert` for programmer errors, never for input) end the process.

## Cleanup

Acquire in order, release in reverse, from one exit:

```c
int load(const char *path, struct cfg *out) {
    int rc = -1;
    FILE *f = NULL;
    char *buf = NULL;

    if (!(f = fopen(path, "rb"))) goto out;
    if (!(buf = malloc(BUF_SIZE))) goto out;
    if (parse(f, buf, BUF_SIZE, out) != 0) goto out;
    rc = 0;
out:
    free(buf);
    if (f) fclose(f);
    return rc;
}
```

- Initialize every resource to NULL or -1 at the top so the cleanup is safe from any `goto`.
- Open files with `O_CLOEXEC` (`"rbe"` with glibc, or `fcntl`) so descriptors do not leak into children.
- Unlock every mutex on the error path too.

## Messages and logs

- Errors to users say what failed and with which input (`"cannot open %s: %s", path, strerror(err)`), never secrets or raw memory.
- Write diagnostics to `stderr` or `syslog` with a literal format string; exit codes follow `sysexits.h` or 0/1/2 consistently.

## Prove it

Test each error path: a missing file, a failed allocation (inject it), a short read, invalid numbers. Run the tests under AddressSanitizer with leak detection to show nothing leaks on failure.
