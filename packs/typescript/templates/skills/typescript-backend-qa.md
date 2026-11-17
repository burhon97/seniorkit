---
name: typescript-backend-qa
description: QA-test this TypeScript backend as a running service - start it, then exercise every endpoint over HTTP for success, validation, auth, errors, limits, and concurrency. Use when QA-testing an API, a route, or the whole backend before a release.
---

# Backend QA

Framework: {{facet "framework"}}.

## Start the service

```sh
{{if has "script" "dev"}}{{run "dev"}}{{else if has "script" "start"}}{{run "start"}}{{else}}npx --no-install tsx src/index.ts{{end}}
```

Run it in the background, wait until it answers (`curl -s -o /dev/null -w "%{http_code}" "$BASE/"`), and stop it when you are done. If the port is already taken (`lsof -i :<port>`), start on a free one instead and use that URL; never stop a process you did not start. Set `BASE` to its URL{{if has "framework" "next"}} (`http://localhost:3000`; Route Handlers live under `/api`){{else if has "framework" "nuxt"}} (`http://localhost:3000`; server routes in `server/api` live under `/api`){{else if has "framework" "nestjs"}} (`http://localhost:3000`, plus any `setGlobalPrefix` from `main.ts`){{else if has "framework" "sveltekit"}} (`http://localhost:5173`; `+server.ts` routes live at their folder's path, and form actions take `POST` with form data){{end}}. Use a local or test database only{{if has "orm" "prisma"}}; apply migrations with `npx prisma migrate dev` first{{end}}.

## Endpoint matrix

Find every route in the code, then call each one with `curl -s -i` and check the status code, the body shape, and the headers:

| Case | Expect |
| --- | --- |
| Valid request | 2xx with exactly the documented fields, no internal ids or secrets |
| Missing, wrong-type, too-long, and unknown fields | 400 with a clear message, nothing saved |
| Malformed JSON, wrong `Content-Type` | 400 or 415, not 500 |
| No credentials, expired or tampered token | 401 |
| Another user's resource | 403 or 404, never the data |
| Unknown id, unknown route, wrong method | 404 or 405 |
| Oversized body | 413, the server stays up |
| Same create request twice, or 10 in parallel (`seq 10 \| xargs -P10 -I{} curl ...`) | No duplicates or corrupted data |
| A dependency down (stop the database) | 5xx with a generic message, no stack trace; recovers when it is back |

## Also check

- Error responses never include stack traces, SQL, file paths, or library versions.
- Data written by one request is returned correctly by the next, and survives a restart.
- CORS allows only the expected origins; security headers are present.
- Response times are reasonable for normal requests; note anything over a second.

## Evidence

For each bug, record the exact `curl` command, the status code, the response body, and relevant server log lines.
