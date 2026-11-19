---
name: kotlin-api-endpoint
description: Add or change an HTTP endpoint in this Kotlin Spring Boot service with validated DTOs, authorization, one error mapping, and tests. Use when creating a route, controller, request or response type, or changing an API contract.
---

# Add an endpoint

Framework: spring-boot. Find an existing endpoint and mirror its package, DTOs, service, and tests before writing anything.

## Steps

1. **Controller.** A `@RestController` method (`@PostMapping("/api/notes")`) that takes `@Valid @RequestBody req: CreateNoteRequest` and an authenticated principal (`@AuthenticationPrincipal`), and returns a response DTO with the right status (`ResponseEntity.status(CREATED).body(...)`).
2. **Validate.** Request DTOs are `data class`es with Jakarta constraints on the field target (`@field:NotBlank @field:Size(max = 200) val title: String`); invalid input becomes a 400 ProblemDetail in the `@RestControllerAdvice`.
3. **Authorize.** The SecurityFilterChain denies by default; check the specific record in the service (owner id in the query, or `@PreAuthorize`). Return 404 for records the caller may not see.
4. **Service.** Logic and `@Transactional` live in a service injected through the constructor; controllers never touch repositories or entities.
5. **Respond** with a response DTO built from the entity (`NoteResponse.from(note)`), never the entity.
6. **Errors.** Services throw domain exceptions (`NoteNotFound`); the `@RestControllerAdvice` maps them to status codes and a generic body. Never send exception messages or stack traces.
7. **Suspend** handlers and services that call other services or the database (Spring MVC and WebFlux accept `suspend fun`); never `runBlocking`.

## Tests

Cover success (status and JSON shape), each invalid field, unauthenticated, another user's record, and not found with `@WebMvcTest` + MockMvc (`mockMvc.post("/api/notes") { ... }.andExpect { status { isBadRequest() } }`). Then run:

```sh
./gradlew check
```
