---
name: kotlin-api-endpoint
description: Add or change an HTTP endpoint in this Kotlin {{if has "framework" "ktor"}}Ktor{{else}}Spring Boot{{end}} service with validated DTOs, authorization, one error mapping, and tests. Use when creating a route, controller, request or response type, or changing an API contract.
---

# Add an endpoint

Framework: {{facet "framework"}}. Find an existing endpoint and mirror its package, DTOs, service, and tests before writing anything.

## Steps
{{- if has "framework" "spring-boot"}}

1. **Controller.** A `@RestController` method (`@PostMapping("/api/notes")`) that takes `@Valid @RequestBody req: CreateNoteRequest` and an authenticated principal (`@AuthenticationPrincipal`), and returns a response DTO with the right status (`ResponseEntity.status(CREATED).body(...)`).
2. **Validate.** Request DTOs are `data class`es with Jakarta constraints on the field target (`@field:NotBlank @field:Size(max = 200) val title: String`); invalid input becomes a 400 ProblemDetail in the `@RestControllerAdvice`.
3. **Authorize.** The SecurityFilterChain denies by default; check the specific record in the service (owner id in the query, or `@PreAuthorize`). Return 404 for records the caller may not see.
4. **Service.** Logic and `@Transactional` live in a service injected through the constructor; controllers never touch repositories or entities.
5. **Respond** with a response DTO built from the entity (`NoteResponse.from(note)`), never the entity.
{{- else}}

1. **Route.** Add it to the feature's `Route` extension (`fun Route.noteRoutes(service: NoteService)`), inside `authenticate("auth-jwt") { }` when it needs a user.
2. **Validate.** Receive a `@Serializable` request DTO (`call.receive<CreateNoteRequest>()`) and validate it with the `RequestValidation` plugin or explicit checks; reject unknown fields (`ignoreUnknownKeys = false` in the Json configuration).
3. **Authorize.** Read the principal (`call.principal<JWTPrincipal>()`) and check in the service that it may act on this record; respond 404 for records the caller may not see.
4. **Service.** Logic and transactions live in a service class; the route only maps request to response.
5. **Respond** with a `@Serializable` response DTO and the right status (`call.respond(HttpStatusCode.Created, NoteResponse.from(note))`).
{{- end}}
6. **Errors.** Services throw domain exceptions (`NoteNotFound`); {{if has "framework" "spring-boot"}}the `@RestControllerAdvice`{{else}}the StatusPages plugin{{end}} maps them to status codes and a generic body. Never send exception messages or stack traces.
7. **Suspend** handlers and services that call other services or the database{{if has "framework" "spring-boot"}} (Spring MVC and WebFlux accept `suspend fun`){{end}}; never `runBlocking`.

## Tests

Cover success (status and JSON shape), each invalid field, unauthenticated, another user's record, and not found{{if has "framework" "spring-boot"}} with `@WebMvcTest` + MockMvc (`mockMvc.post("/api/notes") { ... }.andExpect { status { isBadRequest() } }`){{else}} with `testApplication { client.post("/api/notes") { ... } }`{{end}}. Then run:

```sh
{{jvm "-B verify" "check"}}
```
