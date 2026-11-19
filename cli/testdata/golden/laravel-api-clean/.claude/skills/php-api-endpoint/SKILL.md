---
name: php-api-endpoint
description: Add or change an HTTP endpoint in this PHP project with validation, authorization, safe errors, and tests. Use when creating a route, controller action, or API resource.
---

# Add an endpoint

Framework: laravel. Find an existing endpoint and mirror its route file, controller, request, and response classes before writing anything.

## Steps

1. **Route.** Add it to `routes/api.php` (or `web.php` for pages) with a name and the right middleware (`auth:sanctum`, `throttle`); bind models with route model binding (`{invoice}`).
2. **Validate.** Create a FormRequest (`php artisan make:request StoreInvoiceRequest`): `rules()` for every field and `authorize()` for the policy check. Use only `$request->validated()`; never `$request->all()`.
3. **Authorize** the record: `$this->authorize('update', $invoice)` or `Gate::authorize(...)` with a policy. Return 404 for records the caller may not see.
4. **Logic** goes in an action or service class injected into the controller; the controller only wires request to response.
5. **Respond** with an API Resource (`InvoiceResource`) listing exactly the fields to expose, never a raw model, and the right status (`201` with `->response()->setStatusCode(201)`).
6. **Errors.** Return a generic message with the right status (400/422, 401, 403/404, 409); log details with context. Never return an exception message, a stack trace, or SQL.

## Tests

Cover success (status and JSON shape), each invalid field, unauthenticated, another user's record, and not found, with `$this->postJson(...)->assertStatus(422)->assertJsonValidationErrors([...])`. Then run:

```sh
composer test
./vendor/bin/phpstan analyse
```
