---
name: php-api-endpoint
description: Add or change an HTTP endpoint in this PHP project with validation, authorization, safe errors, and tests. Use when creating a route, controller action, or API resource.
---

# Add an endpoint

Framework: symfony. Find an existing endpoint and mirror its route file, controller, request, and response classes before writing anything.

## Steps

1. **Route.** A controller method with `#[Route('/api/invoices', methods: ['POST'], name: 'invoice_create')]`.
2. **Validate.** Map the body to a DTO with `#[MapRequestPayload] CreateInvoice $input` (query: `#[MapQueryString]`); put constraints (`#[Assert\NotBlank]`, `#[Assert\Length(max: 200)]`) on the DTO. Invalid input becomes a 422 on its own.
3. **Authorize** the record with a voter: `#[IsGranted('EDIT', 'invoice')]` or `$this->denyAccessUnlessGranted('EDIT', $invoice)`.
4. **Logic** goes in an autowired service; the controller only maps request to response.
5. **Respond** with `$this->json($dto, 201)` from a response DTO or serializer groups, never a whole entity.
6. **Errors.** Return a generic message with the right status (400/422, 401, 403/404, 409); log details with context. Never return an exception message, a stack trace, or SQL.

## Tests

Cover success (status and JSON shape), each invalid field, unauthenticated, another user's record, and not found, with `WebTestCase` and `$client->jsonRequest(...)`. Then run:

```sh
./vendor/bin/phpunit
./vendor/bin/phpstan analyse
```
