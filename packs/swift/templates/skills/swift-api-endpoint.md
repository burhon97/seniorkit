---
name: swift-api-endpoint
description: Add or change an HTTP endpoint in this Swift {{if has "framework" "hummingbird"}}Hummingbird{{else}}Vapor{{end}} server with validated DTOs, authentication, one error mapping, and tests. Use when creating a route, controller, request or response type, or changing an API contract.
---

# Add an endpoint

Framework: {{facet "framework"}}. Find an existing route and mirror its controller, DTOs, and tests before writing anything.

## Steps
{{- if has "framework" "vapor"}}

1. **Route.** Add it to the feature's `RouteCollection` (`func boot(routes: any RoutesBuilder)`), inside the authenticated group (`routes.grouped(UserToken.authenticator(), User.guardMiddleware())`) when it needs a user.
2. **Validate, then decode.** Request DTOs are `Content` and `Validatable` structs: `try CreateNote.validate(content: req)`, then `let input = try req.content.decode(CreateNote.self)`. Cap large bodies with `body: .collect(maxSize: "1mb")`.
3. **Authorize.** `let user = try req.auth.require(User.self)`; query by owner (`Note.query(on: req.db).filter(\.$owner.$id == user.requireID())`) and throw `Abort(.notFound)` for records the caller may not see.
4. **Logic** lives in a service or the model layer; the handler maps request to response.
5. **Respond** with a response DTO (`NoteDTO(note)`), never a Fluent model, and the right status (`Response(status: .created, ...)` or `HTTPStatus`).
{{- else}}

1. **Route.** Add it to the feature's `RouteCollection` or router group, behind the authentication middleware when it needs a user.
2. **Validate, then decode.** Decode a `Decodable` DTO (`try await request.decode(as: CreateNote.self, context: context)`) and validate every field explicitly; cap body sizes.
3. **Authorize.** Read the identity from the request context and query by owner; throw `HTTPError(.notFound)` for records the caller may not see.
4. **Logic** lives in a service; the handler maps request to response.
5. **Respond** with a `ResponseEncodable` DTO and the right status.
{{- end}}
6. **Errors.** Throw domain errors and map them once ({{if has "framework" "vapor"}}`AbortError` conformance or an `ErrorMiddleware`{{else}}`HTTPResponseError`{{end}}); never send error descriptions, stack traces, or SQL to clients.
7. **Async all the way:** handlers are `async throws`; never block an event loop with `.wait()` or synchronous I/O.

## Tests

Cover success (status and body), each invalid field, unauthenticated, another user's record, and not found{{if has "framework" "vapor"}} with `VaporTesting` (`try await app.testing().test(.POST, "notes", beforeRequest: { try $0.content.encode(input) }, afterResponse: { #expect($0.status == .created) })`){{end}}. Then run:

```sh
swift test
```
