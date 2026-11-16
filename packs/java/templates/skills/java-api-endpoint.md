---
name: java-api-endpoint
description: Add or change a REST endpoint in this Java service with DTOs, Bean Validation, authorization, one error mapping, and tests. Use when creating a controller, resource, handler method, or request/response type.
---

# Add an API endpoint

Framework: {{facet "framework"}}. Find an existing endpoint and mirror its package layout and naming before writing anything. Keep the handler thin: validate, authorize, call a service, map to a response DTO.

## Steps
{{if has "framework" "spring-boot"}}
1. **Controller.** Add the method to the `@RestController` of its domain with an explicit mapping (`@PostMapping("/items")`) and status (`ResponseEntity.created(...)` or `@ResponseStatus`).{{if has "web" "webflux"}} Return `Mono`/`Flux` and never call `.block()`.{{end}}
2. **DTOs.** Define `record` request and response types with constraints (`@NotBlank`, `@Size(max = ...)`, `@Positive`) and take the body as `@Valid @RequestBody CreateItemRequest req`. Never accept or return a JPA entity.
3. **Service.** Inject it through the constructor; the controller holds no logic and no repository.
{{- else if has "framework" "quarkus"}}
1. **Resource.** Add the method to the JAX-RS resource of its domain (`@POST`, `@Path`, `@Produces(MediaType.APPLICATION_JSON)`) and return a `RestResponse` or `Response` with an explicit status.
2. **DTOs.** `record` request and response types with Bean Validation constraints, taken as `@Valid` parameters. Never expose Panache entities directly.
3. **Service.** An `@ApplicationScoped` bean injected through the constructor holds the logic.
{{- else}}
1. **Controller.** Add the method to the `@Controller` of its domain (`@Post("/items")`) with an explicit `HttpResponse` status.
2. **DTOs.** `@Serdeable` records with Bean Validation constraints, taken as `@Valid @Body` parameters.
3. **Service.** A `@Singleton` bean injected through the constructor holds the logic.
{{- end}}
4. **Authorize.** Check that the caller may act on this resource (ownership or role), not only that they are signed in{{if has "auth" "spring-security"}} (`@PreAuthorize` with a method on the service, or an explicit check){{end}}. Return 404 rather than 403 when revealing existence would leak data.
5. **Errors.** Services throw domain exceptions (`ItemNotFoundException`); one {{if has "framework" "spring-boot"}}`@RestControllerAdvice` maps them to `ProblemDetail` responses{{else}}exception mapper turns them into status codes{{end}}. Clients get a generic message; the log gets the exception with context, without secrets or personal data.
6. **Data.** Query through the repository or bind parameters; never concatenate input into SQL or JPQL. Paginate list endpoints with a maximum page size.

## Tests

Cover success, each invalid field, missing auth, another user's resource, not found, and a service failure.
{{- if has "framework" "spring-boot"}} Use `@WebMvcTest` with `MockMvc`{{if has "web" "webflux"}} (or `@WebFluxTest` with `WebTestClient`){{end}} and a mocked service, plus one `@SpringBootTest` flow.{{else if has "framework" "quarkus"}} Use `@QuarkusTest` with REST Assured.{{else}} Use `@MicronautTest` with the HTTP client.{{end}} Then run:

```sh
{{jvm "verify" "check"}}
```
