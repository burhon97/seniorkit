---
name: python-api-endpoint
description: Add or change an API endpoint or view in this Python service with input validation, authorization, safe errors, and tests. Use when creating a route, view, serializer, or request/response model.
---

# Add an API endpoint

Framework: {{facet "framework"}}. Find an existing endpoint and mirror its module layout and naming before writing anything. Keep the handler thin: validate, authorize, call a service function, return a response.

## Steps
{{if has "framework" "fastapi"}}
1. **Route.** Add it to the router of its domain module with an explicit `response_model` and status code. Put it behind the same auth dependency (`Depends(get_current_user)`) as its neighbours unless it is deliberately public.
2. **Models.** Define Pydantic request and response models with field constraints (`Field(min_length=..., max_length=...)`) and `model_config = ConfigDict(extra="forbid")`. Never return an ORM object without a response model.
3. **Dependencies.** Get the database session through `Depends`. In `async def` routes, await only async I/O; use a plain `def` route for blocking libraries.
{{- else if has "framework" "django"}}
1. **URL and view.** Add the path next to similar ones and protect the view (`LoginRequiredMixin`, `@login_required`, or DRF `permission_classes`) unless it is deliberately public.
2. **Validate** with a form or serializer (`is_valid(raise_exception=True)`) and use only `cleaned_data` or `validated_data`, never `request.POST` or `request.data` directly.
3. **Query** through the ORM. Filter by the current user in the queryset itself (`Item.objects.filter(owner=request.user)`), so other users' rows are never loaded.
{{- else}}
1. **Route.** Register it on the blueprint of its domain and protect it like its neighbours unless it is deliberately public.
2. **Validate** the JSON body with a schema (Pydantic or marshmallow) and reject unknown fields; query and path parameters are input too.
3. **Session.** Use the app's database session helper; never open connections inside the view.
{{- end}}
4. **Authorize.** Check that the caller may act on this resource (ownership or role), not only that they are logged in. Return 404 rather than 403 when revealing existence would leak data.
5. **Errors.** Raise domain exceptions in services and map them to status codes in one place. Clients get a generic message; log the exception with context, without secrets or personal data.
6. **SQL.** Use the ORM or bound parameters for every value; never format SQL with f-strings, `%`, or `+`.

## Tests

Write pytest tests covering: success, invalid body, missing auth, another user's resource, and a service error.
{{- if has "framework" "fastapi"}} Use `TestClient(app)` and `app.dependency_overrides` for the session and user.{{end}}
{{- if has "framework" "django"}} Use the Django test client with a logged-in and an anonymous user.{{end}} Then run:

```sh
{{py "pytest"}}
{{- if has "lint" "ruff"}}
{{py "ruff check ."}}
{{- end}}
```
