---
name: python-api-qa
description: QA-test this Python service as a running server - start it, then exercise every endpoint or view over HTTP for success, validation, auth, errors, limits, and concurrency. Use when QA-testing an API, a view, or the whole service before a release.
---

# Python service QA

Framework: fastapi.

## Start the server

```sh
uv run uvicorn <module>:app --port 8000   # find the module that creates the FastAPI app
```

Run it in the background, wait until it answers, and set `BASE=http://localhost:8000`. If port 8000 is already taken (`lsof -i :8000`), use a free one; never stop a process you did not start. Use a local or test database only. The OpenAPI schema at `$BASE/openapi.json` lists every route.

## Endpoint matrix

Call each route with `curl -s -i` and check the status code, the body, and the headers:

| Case | Expect |
| --- | --- |
| Valid request | 2xx with exactly the documented fields |
| Missing, wrong-type, too-long, and unknown fields | 400 or 422, nothing saved |
| Malformed JSON, wrong `Content-Type` | 400, 415, or 422, not 500 |
| Signed out, expired or tampered token or session | 401 or a redirect to sign-in |
| Another user's resource | 403 or 404, never the data |
| Unknown id, unknown route, wrong method | 404 or 405 |
| Form posts without a CSRF token | 403 |
| 10 parallel writes (`seq 10 \| xargs -P10 -I{} curl ...`) | No duplicates, no 500s |
| Database stopped | 5xx with a generic message; recovers when it is back |

## Also check

- `DEBUG` is off in the configuration you test, and error pages show no tracebacks or settings.
- Data survives a server restart; time zones and non-ASCII text round-trip correctly.
- Run the existing suite: `uv run pytest`.

## Evidence

For each bug, record the exact `curl` command, the status code, the response body, and the relevant server log lines.
