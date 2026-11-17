---
name: typescript-backend-errors
description: Handle errors, logging, and observability in this TypeScript backend like a senior engineer - typed domain errors, one mapping to HTTP, structured logs without secrets, and traceable requests. Use when adding error handling, logging, health checks, or debugging production failures.
---

# Errors and observability

Framework: {{facet "framework"}}. Find the existing error types, error middleware, and logger and use them; never add a second logger or ad-hoc `console.log`.

## Errors

1. **Typed domain errors.** Services throw small error classes (`NotFoundError`, `ConflictError`, `ForbiddenError`) carrying a code, never HTTP responses. Infrastructure errors are wrapped with context (`new Error("load invoice", { cause: err })`).
2. **Map once.** One place translates domain errors to status codes and a generic client message{{if has "framework" "fastify"}} (`setErrorHandler`){{else if has "framework" "express"}} (the final error middleware){{else if has "framework" "next"}} (a shared helper used by every Route Handler and Server Action){{else if has "framework" "nuxt"}} (a helper in `server/utils/` that turns them into `createError({ statusCode, statusMessage })`){{else if has "framework" "nestjs"}} (one global exception filter, `@Catch()`, registered in `main.ts`){{else if has "framework" "sveltekit"}} (`handleError` in `hooks.server.ts` for unexpected errors; `error(status, message)` for expected ones){{end}}. Unknown errors become 500 with a generic message.
3. **Never swallow.** No empty `catch`; no `catch` that logs and continues as if nothing happened. Either handle (retry, fallback, translate) or rethrow.
4. **Async safety.** Every promise is awaited or explicitly handled; no floating promises. Register `unhandledRejection` handling that logs and exits so the process manager restarts cleanly.
5. **Validate at the edge** so errors deep inside are bugs, not user input problems.

## Logging

- Structured JSON logs (pino or the existing logger) with a level, message, and fields, not string concatenation.
- Every request gets a request ID (from an incoming header or generated) that is attached to every log line and returned in the response.
- Log each error once, where it is handled, with the stack and context (user id, resource id, operation).
- Never log secrets, tokens, passwords, full request bodies, or personal data; redact by key in the logger config.
- `info` for business events, `warn` for handled anomalies, `error` for failures someone must look at.

## Observability

- A cheap liveness endpoint and a readiness endpoint that checks dependencies (database, cache).
- Time external calls and queries; set timeouts on every outbound HTTP and database call.
- Emit metrics or traces through the existing setup (OpenTelemetry if present) for latency, error rate, and throughput per route.

## Done when

Each failure path returns the right status with a generic message, logs exactly once with context, and is covered by a test.
