---
name: swift-api-endpoint
description: Add or change an HTTP endpoint in this Swift Vapor server with validated DTOs, authentication, one error mapping, and tests. Use when creating a route, controller, request or response type, or changing an API contract.
---

# Add an endpoint

Framework: vapor. Find an existing route and mirror its controller, DTOs, and tests before writing anything.

## Steps

1. **Route.** Add it to the feature's `RouteCollection` (`func boot(routes: any RoutesBuilder)`), inside the authenticated group (`routes.grouped(UserToken.authenticator(), User.guardMiddleware())`) when it needs a user.
2. **Validate, then decode.** Request DTOs are `Content` and `Validatable` structs: `try CreateNote.validate(content: req)`, then `let input = try req.content.decode(CreateNote.self)`. Cap large bodies with `body: .collect(maxSize: "1mb")`.
3. **Authorize.** `let user = try req.auth.require(User.self)`; query by owner (`Note.query(on: req.db).filter(\.$owner.$id == user.requireID())`) and throw `Abort(.notFound)` for records the caller may not see.
4. **Logic** lives in a service or the model layer; the handler maps request to response.
5. **Respond** with a response DTO (`NoteDTO(note)`), never a Fluent model, and the right status (`Response(status: .created, ...)` or `HTTPStatus`).
6. **Errors.** Throw domain errors and map them once (`AbortError` conformance or an `ErrorMiddleware`); never send error descriptions, stack traces, or SQL to clients.
7. **Async all the way:** handlers are `async throws`; never block an event loop with `.wait()` or synchronous I/O.

## Tests

Cover success (status and body), each invalid field, unauthenticated, another user's record, and not found with `VaporTesting` (`try await app.testing().test(.POST, "notes", beforeRequest: { try $0.content.encode(input) }, afterResponse: { #expect($0.status == .created) })`). Then run:

```sh
swift test
```
