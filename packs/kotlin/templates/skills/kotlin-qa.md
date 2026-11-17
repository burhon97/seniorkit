---
name: kotlin-qa
description: QA-test this Kotlin {{if has "framework" "ktor"}}Ktor{{else}}Spring Boot{{end}} service as a running server - start it, then exercise every endpoint over HTTP for success, validation, auth, errors, limits, and concurrency. Use when QA-testing an API or the whole service before a release.
---

# QA

Framework: {{facet "framework"}}.

## Start the service

```sh
{{if has "framework" "spring-boot"}}{{jvm "-B spring-boot:run" "bootRun"}}{{else}}{{jvm "-B exec:java" "run"}}{{end}}
```

Run it in the background, wait until it answers (`curl -s -o /dev/null -w "%{http_code}" "$BASE/{{if has "framework" "spring-boot"}}actuator/health{{else}}health{{end}}"`), and stop it when you are done. If the port is taken (`lsof -i :8080`), start on a free one ({{if has "framework" "spring-boot"}}`--args='--server.port=8081'`{{else}}`-Pport=8081` or the `ktor.deployment.port` setting{{end}}); never stop a process you did not start. Set `BASE` to its URL (`http://localhost:8080` by default). Use a local or test database only.

## Endpoint matrix

Find every route ({{if has "framework" "spring-boot"}}`@*Mapping` annotations{{else}}`routing { }` blocks and `Route` extensions{{end}}), then call each with `curl -s -i`:

| Case | Expect |
| --- | --- |
| Valid request | 2xx with exactly the documented fields |
| Missing, wrong-type, too-long, unknown fields | 400 with a clear message, nothing saved |
| Malformed JSON, wrong `Content-Type` | 400 or 415, not 500 |
| No token, expired or tampered token | 401 |
| Another user's record | 403 or 404, never the data |
| Unknown id, unknown route, wrong method | 404 or 405 |
| Oversized body | 413 or 400; the server stays up |
| Same create twice, or 10 in parallel (`seq 10 \| xargs -P10 -I{} curl ...`) | No duplicates or corrupted data |
| Database down | 5xx with a generic body; recovers when it is back |

## Also check

- Error bodies never include stack traces, exception class names, SQL, or framework versions.
- {{if has "framework" "spring-boot"}}`/actuator/env`, `/actuator/heapdump`, and `/actuator/beans` are not reachable{{else}}No debug or development routes respond in the production configuration{{end}}.
- CORS allows only the expected origins; security headers are present.
- Normal requests answer in well under a second; note slow ones.

## Evidence

For each bug, record the exact `curl` command, the status code, the response body, and the relevant log lines.
