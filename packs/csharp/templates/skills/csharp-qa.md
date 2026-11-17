---
name: csharp-qa
description: QA-test this .NET program as a user and an attacker would - run the real app, exercise every endpoint or command on valid, malformed, huge, and hostile input, and check status or exit codes, error bodies, auth, files, concurrency, and resource use. Use when QA-testing a feature or the whole program before a release.
---

# .NET QA

## Start it

```sh
dotnet build -c Release
{{if has "framework" "aspire"}}dotnet run --project <the AppHost project>{{else}}dotnet run --project <the app's .csproj>{{end}}
```

Find the project to run in the solution and the README. Use a local or test database and fake external services only; never point the app at production data.
{{- if has "framework" "aspnetcore"}} Run it in the background, wait until it answers (`curl -s $BASE/health` if a health endpoint exists), and set `BASE` to the URL it prints (or `ASPNETCORE_URLS=http://localhost:5080`). If the port is taken, pick a free one; never stop a process you did not start. An OpenAPI document (`/openapi/v1.json`), if the app has one, lists every route.

## Endpoint matrix

Call each route with `curl -s -i` and check the status code, the body, and the headers:

| Case | Expect |
| --- | --- |
| Valid request | 2xx with exactly the documented fields |
| Missing, wrong-type, too-long, and unknown fields | 400 `ProblemDetails` with field errors, nothing saved |
| Malformed JSON, wrong `Content-Type` | 400 or 415, not 500 |
| Signed out, expired or tampered token or cookie | 401 |
| Another user's resource | 403 or 404, never the data |
| Unknown id, unknown route, wrong method | 404 or 405 |
| Huge page size, body, or upload | Capped, 400, or 413; not slow or 500 |
| `'; DROP TABLE x;--`, `<script>`, `../../etc/passwd` in every text field | Stored or rejected literally, never interpreted |
| 10 parallel writes (`seq 10 \| xargs -P10 -I{} curl ...`) | No duplicates, no 500s, 409 on conflicts |
| Database stopped | 5xx `ProblemDetails` with a generic message; recovers when it is back |

## Also check

- Error bodies show no stack traces, exception types, SQL, or connection strings, and the developer exception page is off when `ASPNETCORE_ENVIRONMENT=Production`.
- Security headers and cookies: `Strict-Transport-Security` over HTTPS, cookies `HttpOnly`, `Secure`, `SameSite`; CORS answers only configured origins.
- Data survives a restart; time zones, decimals, and non-ASCII text round-trip correctly.
{{- else}}

## Input matrix

Run the program for each case and record the exit code, stdout, stderr, and any files it writes:

| Case | Expect |
| --- | --- |
| Documented valid input and options | Correct output, exit 0 |
| No arguments, unknown option, missing value | Usage message, non-zero exit, no stack trace |
| Empty, missing, locked, or read-only file | Clear error naming the input, non-zero exit |
| Very long argument, line, or file (100 MB) | Handled or rejected, memory stays bounded |
| Invalid UTF-8, binary garbage, wrong format | Rejected cleanly, no unhandled exception |
| Numbers: 0, -1, `int.MaxValue`, overflow, `1e999`, `12abc`, another culture's decimal separator | Range or format errors, no wraparound |
| `../../etc/passwd` and symlinks as file names | Refused or kept inside the expected directory |
| Ctrl-C or `SIGTERM` during work | Exits cleanly, temporary files removed |

## Also check

- `Unhandled exception.` in the output, or a crash dump, is a bug: record the full output.
- Files it creates have the expected permissions and content, and no temporary files are left behind.
{{- end}}
- Memory, threads, and handles stay flat over a long or repeated run (`dotnet-counters monitor -n <process>`).
- Run the existing suite: `dotnet test`.

## Evidence

For each bug, record the exact command{{if has "framework" "aspnetcore"}} (`curl` with headers and body){{end}} and input, the status code or exit code, the output, and the relevant log lines.
