---
name: swift-qa
description: QA-test this Swift server as a running service - start it, then exercise every route over HTTP for success, validation, auth, errors, limits, and concurrency. Use when QA-testing an API or the whole service before a release.
---

# QA

Framework: {{facet "framework"}}.

## Start the service

```sh
swift run{{if has "framework" "vapor"}} App serve --hostname 127.0.0.1 --port 8080{{end}}
```

Run it in the background, wait until it answers (`curl -s -o /dev/null -w "%{http_code}" "$BASE/"`), and stop it when you are done. If the port is taken (`lsof -i :8080`), use a free one; never stop a process you did not start. Use a local or test database only{{if has "framework" "vapor"}}; run `swift run App migrate --yes` first{{end}}.

## Route matrix

Find every route ({{if has "framework" "vapor"}}`swift run App routes`{{else}}the router setup{{end}}), then call each with `curl -s -i`:

| Case | Expect |
| --- | --- |
| Valid request | 2xx with exactly the documented fields |
| Missing, wrong-type, too-long, unknown fields | 400 with a clear message, nothing saved |
| Malformed JSON, wrong `Content-Type` | 400 or 415, not 500 |
| No token, expired or tampered token | 401 |
| Another user's record | 403 or 404, never the data |
| Unknown id, unknown route, wrong method | 404 or 405 |
| Oversized body | 413; the server stays up |
| Same create twice, or 10 in parallel (`seq 10 \| xargs -P10 -I{} curl ...`) | No duplicates or corrupted data |
| Database down | 5xx with a generic body; recovers when it is back |

## Also check

- Error bodies never include Swift error descriptions, SQL, or file paths.
- CORS allows only the expected origins; security headers are present.
- Normal requests answer in well under a second; note slow ones.

## Evidence

For each bug, record the exact `curl` command, the status code, the response body, and the relevant log lines.
