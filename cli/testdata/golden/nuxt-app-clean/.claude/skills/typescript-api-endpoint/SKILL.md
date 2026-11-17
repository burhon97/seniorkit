---
name: typescript-api-endpoint
description: Add or change an API endpoint in this TypeScript project with schema validation, authorization, safe errors, and tests. Use when creating a route handler, server action, or REST route.
---

# Add an API endpoint

Framework: nuxt, vue. Find an existing endpoint and mirror its file layout, naming, and helpers before writing anything.

## Steps

1. **Location.** A server route lives in `server/api/` and is named for its method (`server/api/items.post.ts`, `server/api/items/[id].get.ts`); it exports `defineEventHandler`. Shared logic goes in `server/utils/`. Every route is a public endpoint.
2. **Validate input.** Parse the body, params, and query with a Zod schema before using them:
   ```ts
   const body = await readValidatedBody(event, CreateItem.parse)
   // invalid input throws, and h3 answers 400; use getValidatedQuery and getValidatedRouterParams the same way
   ```
   Never spread the raw body into a database call; pick fields from the parsed value.
3. **Authenticate and authorize** inside the handler: the caller must be signed in *and* allowed to act on this resource (ownership or role). Return 404 for resources the caller may not see.
4. **Data access.** Use parameterized queries only.
5. **Errors.** Return a generic message and the right status (400, 401, 404, 409); log details server-side without secrets or personal data. Never return a stack trace or a database error.
6. **Response.** Return an explicit object with only the fields the client needs, never a whole database row.

## Tests

Cover success, invalid input (each required field missing), unauthenticated, another user's resource, and a downstream failure. Then run:

```sh
pnpm lint
pnpm typecheck
pnpm test
```
