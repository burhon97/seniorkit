---
name: java-api-endpoint
description: Add or change a REST endpoint in this Java service with DTOs, Bean Validation, authorization, one error mapping, and tests. Use when creating a controller, resource, handler method, or request/response type.
---

# Add an API endpoint

Framework: spring-boot. Find an existing endpoint and mirror its package layout and naming before writing anything. Keep the handler thin: validate, authorize, call a service, map to a response DTO.

## Steps

1. **Controller.** Add the method to the `@RestController` of its domain with an explicit mapping (`@PostMapping("/items")`) and status (`ResponseEntity.created(...)` or `@ResponseStatus`).
2. **DTOs.** Define `record` request and response types with constraints (`@NotBlank`, `@Size(max = ...)`, `@Positive`) and take the body as `@Valid @RequestBody CreateItemRequest req`. Never accept or return a JPA entity.
3. **Service.** Inject it through the constructor; the controller holds no logic and no repository.
4. **Authorize.** Check that the caller may act on this resource (ownership or role), not only that they are signed in (`@PreAuthorize` with a method on the service, or an explicit check). Return 404 rather than 403 when revealing existence would leak data.
5. **Errors.** Services throw domain exceptions (`ItemNotFoundException`); one `@RestControllerAdvice` maps them to `ProblemDetail` responses. Clients get a generic message; the log gets the exception with context, without secrets or personal data.
6. **Data.** Query through the repository or bind parameters; never concatenate input into SQL or JPQL. Paginate list endpoints with a maximum page size.

## Tests

Cover success, each invalid field, missing auth, another user's resource, not found, and a service failure. Use `@WebMvcTest` with `MockMvc` and a mocked service, plus one `@SpringBootTest` flow. Then run:

```sh
./mvnw verify
```
