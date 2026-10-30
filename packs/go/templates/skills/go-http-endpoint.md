---
name: go-http-endpoint
description: Add or change an HTTP endpoint in this Go service with input validation, authorization, safe errors, and tests. Use when creating a route, handler, or request/response type.
---

# Add an HTTP endpoint

Router: {{facet "router"}}. Follow the handler → service → repository split already in the codebase; find an existing endpoint and mirror its file layout and naming before writing anything.

## Steps

1. **Route.** Register the route next to similar ones, with the method in the pattern{{if has "router" "net-http"}} (`mux.HandleFunc("POST /v1/items", h.createItem)`){{end}}. Put it behind the same auth middleware as its neighbours unless it is deliberately public.
2. **Request type.** Define a request struct for the body. Decode with a size limit and reject unknown fields:
   ```go
   r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
   dec := json.NewDecoder(r.Body)
   dec.DisallowUnknownFields()
   if err := dec.Decode(&req); err != nil { /* 400 */ }
   ```
3. **Validate** every field (required, length, range, format) in one `Validate() error` method before calling the service. Path and query parameters are input too.
4. **Authorize.** Check that the authenticated caller may act on this resource (ownership or role), not only that they are logged in. Return 404 rather than 403 when revealing existence would leak data.
5. **Service call.** Pass `r.Context()` down; the service owns business rules and returns domain errors (`ErrNotFound`, `ErrConflict`), never HTTP codes.
6. **Errors.** Map domain errors to status codes in one place. Clients get a generic message; log the wrapped error with the request ID, without secrets or personal data.
7. **Response.** Use an explicit response struct; never encode a database model directly, so new columns cannot leak.
{{- if has "db_access" "sqlc"}}
8. **Queries.** Add SQL to the sqlc query files and run `sqlc generate`; never build SQL strings.
{{- else if has "database" "postgres"}}
8. **Queries.** Use placeholders (`$1`, `$2`) for every value; never build SQL with `fmt.Sprintf` or `+`.
{{- end}}

## Tests

Write table-driven `httptest` tests for the handler covering: success, invalid body, unknown field, missing auth, another user's resource, and a service error. Then run:

```sh
go test -race ./...
go vet ./...
```
