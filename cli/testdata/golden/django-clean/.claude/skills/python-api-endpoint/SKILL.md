---
name: python-api-endpoint
description: Add or change an API endpoint or view in this Python service with input validation, authorization, safe errors, and tests. Use when creating a route, view, serializer, or request/response model.
---

# Add an API endpoint

Framework: django. Find an existing endpoint and mirror its module layout and naming before writing anything. Keep the handler thin: validate, authorize, call a service function, return a response.

## Steps

1. **URL and view.** Add the path next to similar ones and protect the view (`LoginRequiredMixin`, `@login_required`, or DRF `permission_classes`) unless it is deliberately public.
2. **Validate** with a form or serializer (`is_valid(raise_exception=True)`) and use only `cleaned_data` or `validated_data`, never `request.POST` or `request.data` directly.
3. **Query** through the ORM. Filter by the current user in the queryset itself (`Item.objects.filter(owner=request.user)`), so other users' rows are never loaded.
4. **Authorize.** Check that the caller may act on this resource (ownership or role), not only that they are logged in. Return 404 rather than 403 when revealing existence would leak data.
5. **Errors.** Raise domain exceptions in services and map them to status codes in one place. Clients get a generic message; log the exception with context, without secrets or personal data.
6. **SQL.** Use the ORM or bound parameters for every value; never format SQL with f-strings, `%`, or `+`.

## Tests

Write pytest tests covering: success, invalid body, missing auth, another user's resource, and a service error. Use the Django test client with a logged-in and an anonymous user. Then run:

```sh
poetry run pytest
poetry run ruff check .
```
