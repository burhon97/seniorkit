---
name: dart-server-endpoint
description: Add or change an HTTP endpoint in this Dart {{if has "framework" "dart_frog"}}Dart Frog{{else if has "framework" "serverpod"}}Serverpod{{else}}Shelf{{end}} server with validated input, authentication, safe errors, and tests. Use when creating a route, handler, middleware, or request and response type.
---

# Add an endpoint

Framework: {{facet "framework"}}. Find an existing route and mirror its file, models, and tests before writing anything.

## Steps
{{- if has "framework" "dart_frog"}}

1. **Route.** A file under `routes/` (`routes/notes/[id].dart`) exporting `Future<Response> onRequest(RequestContext context, String id)` that switches on `context.request.method` and returns 405 for others.
2. **Dependencies** come from middleware (`provider<NotesRepository>((_) => repo)` in `_middleware.dart`) and are read with `context.read<NotesRepository>()`.
{{- else if has "framework" "serverpod"}}

1. **Endpoint.** A class extending `Endpoint` in `lib/src/endpoints/`, with `requireLogin` set when it needs a user; run `serverpod generate` after changing it.
2. **Models** are `.spy.yaml` files generated into typed classes; never return database rows the client should not see.
{{- else}}

1. **Route.** Add it to the router (`router.post('/notes', _create)`), inside the authenticated pipeline when it needs a user.
2. **Dependencies** are passed to the handler's class through its constructor, never globals.
{{- end}}
3. **Validate.** Decode the body (`jsonDecode(await request.readAsString())`), check that it is a `Map<String, dynamic>` with the expected types and lengths, and build a typed model; return 400 with a clear message otherwise. Cap body sizes.
4. **Authorize.** Read the authenticated user from the context and check that they may act on the specific record; return 404 for records they may not see.
5. **Respond** with JSON built from a response model (`toJson()`), the right status, and `Content-Type: application/json`.
6. **Errors.** Throw or return typed failures; one middleware turns unexpected exceptions into a generic 500 and logs the details with the stack trace.

## Tests

Cover success, each invalid field, unauthenticated, another user's record, and not found{{if has "framework" "dart_frog"}} by calling `onRequest` with a mocked `RequestContext` (mocktail){{else}} by calling the handler with a `Request` or starting the server on a random port{{end}}. Then run:

```sh
dart test
```
