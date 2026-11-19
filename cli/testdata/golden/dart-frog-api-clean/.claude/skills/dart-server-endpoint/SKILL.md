---
name: dart-server-endpoint
description: Add or change an HTTP endpoint in this Dart Dart Frog server with validated input, authentication, safe errors, and tests. Use when creating a route, handler, middleware, or request and response type.
---

# Add an endpoint

Framework: dart_frog. Find an existing route and mirror its file, models, and tests before writing anything.

## Steps

1. **Route.** A file under `routes/` (`routes/notes/[id].dart`) exporting `Future<Response> onRequest(RequestContext context, String id)` that switches on `context.request.method` and returns 405 for others.
2. **Dependencies** come from middleware (`provider<NotesRepository>((_) => repo)` in `_middleware.dart`) and are read with `context.read<NotesRepository>()`.
3. **Validate.** Decode the body (`jsonDecode(await request.readAsString())`), check that it is a `Map<String, dynamic>` with the expected types and lengths, and build a typed model; return 400 with a clear message otherwise. Cap body sizes.
4. **Authorize.** Read the authenticated user from the context and check that they may act on the specific record; return 404 for records they may not see.
5. **Respond** with JSON built from a response model (`toJson()`), the right status, and `Content-Type: application/json`.
6. **Errors.** Throw or return typed failures; one middleware turns unexpected exceptions into a generic 500 and logs the details with the stack trace.

## Tests

Cover success, each invalid field, unauthenticated, another user's record, and not found by calling `onRequest` with a mocked `RequestContext` (mocktail). Then run:

```sh
dart test
```
