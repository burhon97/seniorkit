---
name: php-api-endpoint
description: Add or change an HTTP endpoint in this PHP project with validation, authorization, safe errors, and tests. Use when creating a route, controller action, or API resource.
---

# Add an endpoint

Framework: {{facet "framework"}}. Find an existing endpoint and mirror its route file, controller, request, and response classes before writing anything.

## Steps
{{- if has "framework" "laravel"}}

1. **Route.** Add it to `routes/api.php` (or `web.php` for pages) with a name and the right middleware (`auth:sanctum`, `throttle`); bind models with route model binding (`{invoice}`).
2. **Validate.** Create a FormRequest (`php artisan make:request StoreInvoiceRequest`): `rules()` for every field and `authorize()` for the policy check. Use only `$request->validated()`; never `$request->all()`.
3. **Authorize** the record: `$this->authorize('update', $invoice)` or `Gate::authorize(...)` with a policy. Return 404 for records the caller may not see.
4. **Logic** goes in an action or service class injected into the controller; the controller only wires request to response.
5. **Respond** with an API Resource (`InvoiceResource`) listing exactly the fields to expose, never a raw model, and the right status (`201` with `->response()->setStatusCode(201)`).
{{- else if has "framework" "symfony"}}

1. **Route.** A controller method with `#[Route('/api/invoices', methods: ['POST'], name: 'invoice_create')]`.
2. **Validate.** Map the body to a DTO with `#[MapRequestPayload] CreateInvoice $input` (query: `#[MapQueryString]`); put constraints (`#[Assert\NotBlank]`, `#[Assert\Length(max: 200)]`) on the DTO. Invalid input becomes a 422 on its own.
3. **Authorize** the record with a voter: `#[IsGranted('EDIT', 'invoice')]` or `$this->denyAccessUnlessGranted('EDIT', $invoice)`.
4. **Logic** goes in an autowired service; the controller only maps request to response.
5. **Respond** with `$this->json($dto, 201)` from a response DTO or serializer groups, never a whole entity.
{{- else}}

1. **Route.** Register it next to similar routes; the handler takes a PSR-7 request and returns a response.
2. **Validate** the parsed body, query, and route arguments with the project's validator (or explicit checks) before using them; reject unknown fields.
3. **Authorize** the record: the caller must be signed in *and* allowed to act on this one.
4. **Logic** goes in a service class; the handler only wires request to response.
5. **Respond** with JSON built from an explicit array of fields and the right status code.
{{- end}}
6. **Errors.** Return a generic message with the right status (400/422, 401, 403/404, 409); log details with context. Never return an exception message, a stack trace, or SQL.

## Tests

Cover success (status and JSON shape), each invalid field, unauthenticated, another user's record, and not found{{if has "framework" "laravel"}}, with `$this->postJson(...)->assertStatus(422)->assertJsonValidationErrors([...])`{{else if has "framework" "symfony"}}, with `WebTestCase` and `$client->jsonRequest(...)`{{end}}. Then run:

```sh
{{if has "composer_script" "test"}}composer test{{else if has "entry" "artisan"}}php artisan test{{else}}./vendor/bin/{{if has "test" "pest"}}pest{{else}}phpunit{{end}}{{end}}
{{if has "static" "phpstan"}}./vendor/bin/phpstan analyse{{else if has "static" "psalm"}}./vendor/bin/psalm{{end}}
```
