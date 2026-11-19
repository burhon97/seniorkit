---
name: kotlin-api-endpoint
description: Add or change an HTTP endpoint in this Kotlin Ktor service with validated DTOs, authorization, one error mapping, and tests. Use when creating a route, controller, request or response type, or changing an API contract.
---

# Add an endpoint

Framework: ktor. Find an existing endpoint and mirror its package, DTOs, service, and tests before writing anything.

## Steps

1. **Route.** Add it to the feature's `Route` extension (`fun Route.noteRoutes(service: NoteService)`), inside `authenticate("auth-jwt") { }` when it needs a user.
2. **Validate.** Receive a `@Serializable` request DTO (`call.receive<CreateNoteRequest>()`) and validate it with the `RequestValidation` plugin or explicit checks; reject unknown fields (`ignoreUnknownKeys = false` in the Json configuration).
3. **Authorize.** Read the principal (`call.principal<JWTPrincipal>()`) and check in the service that it may act on this record; respond 404 for records the caller may not see.
4. **Service.** Logic and transactions live in a service class; the route only maps request to response.
5. **Respond** with a `@Serializable` response DTO and the right status (`call.respond(HttpStatusCode.Created, NoteResponse.from(note))`).
6. **Errors.** Services throw domain exceptions (`NoteNotFound`); the StatusPages plugin maps them to status codes and a generic body. Never send exception messages or stack traces.
7. **Suspend** handlers and services that call other services or the database; never `runBlocking`.

## Tests

Cover success (status and JSON shape), each invalid field, unauthenticated, another user's record, and not found with `testApplication { client.post("/api/notes") { ... } }`. Then run:

```sh
./gradlew check
```
