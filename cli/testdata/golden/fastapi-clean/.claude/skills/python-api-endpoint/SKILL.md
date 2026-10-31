---
name: python-api-endpoint
description: Add or change an API endpoint or view in this Python service with input validation, authorization, safe errors, and tests. Use when creating a route, view, serializer, or request/response model.
---

# Add an API endpoint

Framework: fastapi. Find an existing endpoint and mirror its module layout and naming before writing anything. Keep the handler thin: validate, authorize, call a service function, return a response.

## Steps

1. **Route.** Add it to the router of its domain module with an explicit `response_model` and status code. Put it behind the same auth dependency (`Depends(get_current_user)`) as its neighbours unless it is deliberately public.
2. **Models.** Define Pydantic request and response models with field constraints (`Field(min_length=..., max_length=...)`) and `model_config = ConfigDict(extra="forbid")`. Never return an ORM object without a response model.
3. **Dependencies.** Get the database session through `Depends`. In `async def` routes, await only async I/O; use a plain `def` route for blocking libraries.
4. **Authorize.** Check that the caller may act on this resource (ownership or role), not only that they are logged in. Return 404 rather than 403 when revealing existence would leak data.
5. **Errors.** Raise domain exceptions in services and map them to status codes in one place. Clients get a generic message; log the exception with context, without secrets or personal data.
6. **SQL.** Use the ORM or bound parameters for every value; never format SQL with f-strings, `%`, or `+`.

## Tests

Write pytest tests covering: success, invalid body, missing auth, another user's resource, and a service error. Use `TestClient(app)` and `app.dependency_overrides` for the session and user. Then run:

```sh
uv run pytest
uv run ruff check .
```
