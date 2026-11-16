---
name: java-api-endpoint
description: Add or change a REST endpoint in this Java service with DTOs, Bean Validation, authorization, one error mapping, and tests. Use when creating a controller, resource, handler method, or request/response type.
---

# Add an API endpoint

Framework: quarkus. Find an existing endpoint and mirror its package layout and naming before writing anything. Keep the handler thin: validate, authorize, call a service, map to a response DTO.

## Steps

1. **Resource.** Add the method to the JAX-RS resource of its domain (`@POST`, `@Path`, `@Produces(MediaType.APPLICATION_JSON)`) and return a `RestResponse` or `Response` with an explicit status.
2. **DTOs.** `record` request and response types with Bean Validation constraints, taken as `@Valid` parameters. Never expose Panache entities directly.
3. **Service.** An `@ApplicationScoped` bean injected through the constructor holds the logic.
4. **Authorize.** Check that the caller may act on this resource (ownership or role), not only that they are signed in. Return 404 rather than 403 when revealing existence would leak data.
5. **Errors.** Services throw domain exceptions (`ItemNotFoundException`); one exception mapper turns them into status codes. Clients get a generic message; the log gets the exception with context, without secrets or personal data.
6. **Data.** Query through the repository or bind parameters; never concatenate input into SQL or JPQL. Paginate list endpoints with a maximum page size.

## Tests

Cover success, each invalid field, missing auth, another user's resource, not found, and a service failure. Use `@QuarkusTest` with REST Assured. Then run:

```sh
./gradlew check
```
