---
name: java-api-qa
description: QA-test this Java service as a running server - start it, then exercise every endpoint over HTTP for success, validation, auth, errors, limits, and concurrency. Use when QA-testing an API or the whole service before a release.
---

# Java service QA

Framework: {{facet "framework"}}.

## Start the server

```sh
{{if has "framework" "spring-boot"}}{{jvm "spring-boot:run" "bootRun"}}{{else if has "framework" "quarkus"}}{{jvm "quarkus:dev" "quarkusDev"}}{{else}}{{jvm "mn:run" "run"}}{{end}}
```

Run it in the background, wait until it answers{{if has "framework" "spring-boot"}} (`curl -s localhost:8080/actuator/health`){{end}}, and set `BASE=http://localhost:8080`. If port 8080 is taken (`lsof -i :8080`), start it on a free one{{if has "framework" "spring-boot"}} (`SERVER_PORT=8081`){{else if has "framework" "quarkus"}} (`QUARKUS_HTTP_PORT=8081`){{else}} (`MICRONAUT_SERVER_PORT=8081`){{end}}; never stop a process you did not start. Use a local or test database only. An OpenAPI document, if the project has one, lists every route.

## Endpoint matrix

Call each route with `curl -s -i` and check the status code, the body, and the headers:

| Case | Expect |
| --- | --- |
| Valid request | 2xx with exactly the documented fields |
| Missing, wrong-type, too-long, and unknown fields | 400, nothing saved |
| Malformed JSON, wrong `Content-Type` | 400 or 415, not 500 |
| Signed out, expired or tampered token or session | 401 |
| Another user's resource | 403 or 404, never the data |
| Unknown id, unknown route, wrong method | 404 or 405 |
| Huge page size or body | Capped or 413, not slow or 500 |
| 10 parallel writes (`seq 10 \| xargs -P10 -I{} curl ...`) | No duplicates, no 500s |
| Database stopped | 5xx with a generic message, no stack trace; recovers when it is back |

## Also check

- Error bodies show no stack traces, exception class names, or SQL{{if has "framework" "spring-boot"}}, and `/actuator/env` and `/actuator/heapdump` are not reachable{{end}}.
- Data survives a restart; time zones, decimals, and non-ASCII text round-trip correctly.
- Run the existing suite: `{{jvm "verify" "check"}}`.

## Evidence

For each bug, record the exact `curl` command, the status code, the response body, and the relevant server log lines.
