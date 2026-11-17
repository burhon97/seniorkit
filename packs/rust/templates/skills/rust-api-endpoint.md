---
name: rust-api-endpoint
description: Add or change an HTTP endpoint in this Rust service - typed extractors and validation, thin handlers over services, shared state, one error type mapped to responses, auth, limits, and router tests. Use when adding, changing, or reviewing a route, handler, middleware, or request/response type.
---

# HTTP endpoint

Framework: {{if has "framework" "axum"}}axum (handlers are `async fn` taking extractors, returning `impl IntoResponse`; routes on a `Router` with `with_state`){{else if has "framework" "actix-web"}}Actix Web (handlers take extractors like `web::Json<T>` and `web::Data<AppState>`, return `Result<impl Responder, AppError>`){{else if has "framework" "rocket"}}Rocket (route attributes, request guards for auth, `State<T>` for shared state){{else}}{{facet "framework"}}{{end}}. Follow the module layout of the existing routes.

## Steps

1. **Types first.** A request struct with `#[derive(Deserialize)]` and `#[serde(deny_unknown_fields)]`, and a separate response struct with `#[derive(Serialize)]` listing exactly the fields to return. Never serialize database rows or internal structs straight out.
2. **Validate at the edge.** {{if has "validation" "validator"}}`#[derive(Validate)]` with `#[validate(length(min = 1, max = 200))]` and call `.validate()` in the handler or a custom extractor{{else if has "validation" "garde"}}`#[derive(Validate)]` with `#[garde(length(min = 1, max = 200))]` and call `.validate()` in the handler or a custom extractor{{else}}parse into newtypes with constructors that reject bad values (`Title::parse(s)?`){{end}}. Path ids parse into typed ids; reject, don't clamp.
3. **Thin handler.** Extract, validate, call one service function, map the result. No SQL, no business rules, no `unwrap()` in handlers.
4. **State.** Shared resources (pool, config, clients) live in an `AppState` with `Arc` or cheap-clone fields{{if has "framework" "axum"}}, passed with `State<AppState>`; use `FromRef` for sub-states{{end}}. No globals or `static mut`.
5. **Errors.** One `AppError` enum (`thiserror`) implementing {{if has "framework" "actix-web"}}`ResponseError`{{else}}`IntoResponse`{{end}}: `NotFound` -> 404, `Validation` -> 400/422 with field messages, `Conflict` -> 409, `Unauthorized` -> 401, `Forbidden` -> 403, everything else -> 500 with a fixed body. Log the cause with `tracing::error!(error = ?err)` inside that impl, never send it.
6. **Auth.** Authentication as middleware or an extractor{{if has "auth" "jwt"}} that validates the JWT (algorithm, signature, `exp`, `iss`, `aud`){{end}}; every route is authenticated unless it is listed as public. Ownership checks (`note.owner_id == user.id`) live in the service, for reads and writes alike; answer 404 for other users' resources when existence is private.
7. **Limits.** {{if has "framework" "axum"}}`DefaultBodyLimit::max(..)`, `tower_http::timeout::TimeoutLayer`, and `ConcurrencyLimitLayer` or a rate limiter (`tower_governor`) on login and expensive routes{{else if has "framework" "actix-web"}}`web::JsonConfig::default().limit(..)`, `PayloadConfig`, and a rate limiter (`actix-governor`) on login and expensive routes{{else}}request body size, request timeout, and rate limits on login and expensive routes{{end}}; pagination with a capped `limit`.
8. **Status codes.** 201 with `Location` for creates, 204 for deletes, 200 otherwise; idempotent `PUT` and `DELETE`.
9. **Wire it** in the router next to related routes, with the right middleware stack, and update the OpenAPI spec if the project keeps one (`utoipa`).
10. **Test it** through the router (see the testing skill): success, each validation error, unauthenticated, another user's resource, not found, oversized body.

## Middleware order

{{if has "framework" "axum"}}Layers wrap from the bottom up: `.layer(a).layer(b)` runs `b` first. Put tracing and request ids outermost, then timeouts and limits, then auth closest to the routes that need it (`route_layer` so 404s are not turned into 401s).{{else}}Put tracing and request ids outermost, then timeouts and limits, then authentication closest to the routes that need it.{{end}}

## Review

For each handler: what happens with a missing field, a 10 MB body, another user's id, a slow database, and a panic in a dependency? A panic must not leak details: add `CatchPanicLayer` (tower-http) or the framework's equivalent.
