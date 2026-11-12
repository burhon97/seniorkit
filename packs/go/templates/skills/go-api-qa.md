---
name: go-api-qa
description: QA-test this Go service as a running process - start it, then exercise every endpoint over HTTP for success, validation, auth, errors, limits, concurrency, and graceful shutdown. Use when QA-testing an API, a handler, or the whole service before a release.
---

# Go service QA

Router: {{facet "router"}}.

## Start the service

Find the main package (`cmd/<name>/main.go` or `main.go`) and run it in the background with a local configuration:

```sh
go run ./cmd/<name>   # or: go run .
```

Wait until it answers (`curl -s -o /dev/null -w "%{http_code}" "$BASE/healthz"`, or any route), and set `BASE` to its URL. If the port is already taken (`lsof -i :<port>`), configure a free one and use that URL; never stop a process you did not start. Use a local or test database only{{if has "migrations" "goose"}}; apply migrations with goose first{{else if has "migrations" "golang-migrate"}}; apply migrations with migrate first{{end}}.

## Endpoint matrix

Find every registered route, then call each one with `curl -s -i` and check the status code, the body, and the headers:

| Case | Expect |
| --- | --- |
| Valid request | 2xx with exactly the documented fields |
| Missing, wrong-type, too-long, and unknown fields | 400, nothing saved |
| Malformed JSON, empty body | 400, not 500 |
| No credentials, expired or tampered token | 401 |
| Another user's resource | 403 or 404, never the data |
| Unknown id, unknown route, wrong method | 404 or 405 |
| Body over the size limit | 413, the server stays up |
| 20 parallel writes (`seq 20 \| xargs -P20 -I{} curl ...`) | No duplicates, no 500s, no data races in the log |
| Slow client or long request | Times out cleanly, other requests unaffected |
| Database stopped | 5xx with a generic message; recovers when it is back |

## Also check

- `SIGTERM` (`kill -TERM <pid>`) finishes in-flight requests and exits cleanly.
- Error bodies never contain stack traces, SQL, or file paths; logs carry a request id.
- Health and readiness endpoints reflect the database state.
- Run the existing suite with the race detector: `go test -race ./...`.

## Evidence

For each bug, record the exact `curl` command, the status code, the response body, and the relevant log lines.
