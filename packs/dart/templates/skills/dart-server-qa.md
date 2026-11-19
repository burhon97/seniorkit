---
name: dart-server-qa
description: QA-test this Dart server as a running service - start it, then exercise every route over HTTP for success, validation, auth, errors, limits, and concurrency. Use when QA-testing an API or the whole server before a release.
---

# Server QA

Framework: {{facet "framework"}}.

## Start the server

```sh
{{if has "framework" "dart_frog"}}dart_frog dev --port 8080{{else if has "framework" "serverpod"}}dart bin/main.dart --apply-migrations{{else}}dart run bin/server.dart{{end}}
```

Run it in the background, wait until it answers (`curl -s -o /dev/null -w "%{http_code}" "$BASE/"`), and stop it when you are done. If the port is taken (`lsof -i :8080`), use a free one (`PORT=8081`); never stop a process you did not start. Use a local or test database only.

## Route matrix

Find every route ({{if has "framework" "dart_frog"}}the files under `routes/`{{else if has "framework" "serverpod"}}the endpoints under `lib/src/endpoints/`{{else}}the router setup{{end}}), then call each with `curl -s -i`:

| Case | Expect |
| --- | --- |
| Valid request | 2xx with exactly the documented fields |
| Missing, wrong-type, too-long, unknown fields | 400 with a clear message, nothing saved |
| Malformed JSON | 400, not 500 |
| No token, expired or tampered token | 401 |
| Another user's record | 403 or 404, never the data |
| Unknown id, unknown route, wrong method | 404 or 405 |
| Oversized body | 413 or 400; the server stays up |
| Same create twice, or 10 in parallel (`seq 10 \| xargs -P10 -I{} curl ...`) | No duplicates or corrupted data |

## Also check

- Error bodies never include Dart stack traces or exception messages.
- CORS allows only the expected origins; security headers are present.
- Normal requests answer in well under a second.

## Evidence

For each bug, record the exact `curl` command, the status code, the response body, and the relevant server log lines.
