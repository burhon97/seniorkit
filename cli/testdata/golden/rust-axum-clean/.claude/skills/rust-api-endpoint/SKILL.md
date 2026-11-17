---
name: rust-api-endpoint
description: Add or change an HTTP endpoint in this Rust service - typed extractors and validation, thin handlers over services, shared state, one error type mapped to responses, auth, limits, and router tests. Use when adding, changing, or reviewing a route, handler, middleware, or request/response type.
---

# HTTP endpoint

Framework: axum (handlers are `async fn` taking extractors, returning `impl IntoResponse`; routes on a `Router` with `with_state`). Follow the module layout of the existing routes.

## Steps

1. **Types first.** A request struct with `#[derive(Deserialize)]` and `#[serde(deny_unknown_fields)]`, and a separate response struct with `#[derive(Serialize)]` listing exactly the fields to return. Never serialize database rows or internal structs straight out.
2. **Validate at the edge.** parse into newtypes with constructors that reject bad values (`Title::parse(s)?`). Path ids parse into typed ids; reject, don't clamp.
3. **Thin handler.** Extract, validate, call one service function, map the result. No SQL, no business rules, no `unwrap()` in handlers.
4. **State.** Shared resources (pool, config, clients) live in an `AppState` with `Arc` or cheap-clone fields, passed with `State<AppState>`; use `FromRef` for sub-states. No globals or `static mut`.
5. **Errors.** One `AppError` enum (`thiserror`) implementing `IntoResponse`: `NotFound` -> 404, `Validation` -> 400/422 with field messages, `Conflict` -> 409, `Unauthorized` -> 401, `Forbidden` -> 403, everything else -> 500 with a fixed body. Log the cause with `tracing::error!(error = ?err)` inside that impl, never send it.
6. **Auth.** Authentication as middleware or an extractor that validates the JWT (algorithm, signature, `exp`, `iss`, `aud`); every route is authenticated unless it is listed as public. Ownership checks (`note.owner_id == user.id`) live in the service, for reads and writes alike; answer 404 for other users' resources when existence is private.
7. **Limits.** `DefaultBodyLimit::max(..)`, `tower_http::timeout::TimeoutLayer`, and `ConcurrencyLimitLayer` or a rate limiter (`tower_governor`) on login and expensive routes; pagination with a capped `limit`.
8. **Status codes.** 201 with `Location` for creates, 204 for deletes, 200 otherwise; idempotent `PUT` and `DELETE`.
9. **Wire it** in the router next to related routes, with the right middleware stack, and update the OpenAPI spec if the project keeps one (`utoipa`).
10. **Test it** through the router (see the testing skill): success, each validation error, unauthenticated, another user's resource, not found, oversized body.

## Middleware order

Layers wrap from the bottom up: `.layer(a).layer(b)` runs `b` first. Put tracing and request ids outermost, then timeouts and limits, then auth closest to the routes that need it (`route_layer` so 404s are not turned into 401s).

## Review

For each handler: what happens with a missing field, a 10 MB body, another user's id, a slow database, and a panic in a dependency? A panic must not leak details: add `CatchPanicLayer` (tower-http) or the framework's equivalent.
