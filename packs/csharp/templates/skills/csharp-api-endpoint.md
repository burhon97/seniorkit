---
name: csharp-api-endpoint
description: Add or change an HTTP endpoint in this ASP.NET Core app with request and response DTOs, validation, authorization, one error mapping, and tests. Use when creating a minimal API route, a controller action, or a request/response type.
---

# Add an API endpoint

Find an existing endpoint and mirror its file layout, naming, and registration before writing anything. Keep the handler thin: bind, validate, authorize, call a service, map to a response DTO.

## Steps
{{if has "api" "controllers"}}
1. **Action.** Add the method to the `[ApiController]` of its domain with an explicit route and verb (`[HttpPost("items")]`), `[ProducesResponseType]` for each status, and a return type of `ActionResult<ItemResponse>` (`CreatedAtAction(...)` for creates).
{{- else}}
1. **Route.** Map it on the route group of its domain (`var items = app.MapGroup("/items").RequireAuthorization();`) with a named handler, and return `TypedResults` (`Results<Created<ItemResponse>, ValidationProblem, NotFound>`) so the status codes are part of the signature.
{{- end}}
2. **DTOs.** `public sealed record CreateItemRequest(string Name, int Quantity);` and a separate response record. {{if has "validation" "fluentvalidation"}}Add an `AbstractValidator<CreateItemRequest>` with every rule (`NotEmpty`, `MaximumLength`, `InclusiveBetween`) and run it before the service.{{else}}Put data annotations on the request (`[Required]`, `[StringLength(100)]`, `[Range(1, 1000)]`){{if not (has "api" "controllers")}} and validate them (`builder.Services.AddValidation()` on .NET 10+, or an endpoint filter){{end}}.{{end}}{{if has "orm" "efcore"}} Never accept or return an EF Core entity.{{end}}
3. **Service.** Inject it through the constructor (or a handler parameter); it takes the DTO and a `CancellationToken` and holds the logic. The endpoint holds no queries.
4. **Authorize.** Check that the caller may act on this resource (ownership, tenant, or role through a policy), not only that they are signed in. Return 404 rather than 403 when revealing existence would leak data. Mark public endpoints `AllowAnonymous()` explicitly.
5. **Errors.** Services throw domain exceptions (`ItemNotFoundException`); one `IExceptionHandler` (with `AddProblemDetails()`) maps them to `ProblemDetails` responses. Clients get a generic message; the log gets the exception with context, without secrets or personal data.
6. **Data.** {{if has "orm" "efcore"}}Query with LINQ and `AsNoTracking()` for reads, projecting with `Select` to the response DTO{{else if has "orm" "dapper"}}Query with Dapper and `@parameters`{{else}}Use parameterized queries{{end}}; never build SQL from input. Paginate list endpoints with a maximum page size, and pass the `CancellationToken` to every async call.
7. **Limits.** Cap body size for uploads (`[RequestSizeLimit]` or `WithMetadata(new RequestSizeLimitAttribute(...))`) and add rate limiting (`RequireRateLimiting`) to expensive or unauthenticated routes.

## Tests

Cover success, each invalid field, missing auth, another user's resource, not found, and a service failure. Use `WebApplicationFactory<Program>` and its `HttpClient`, asserting the status code and the JSON body; replace external services in `ConfigureTestServices`. Then run:

```sh
dotnet test
```
