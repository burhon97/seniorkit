---
name: typescript-api-endpoint
description: Add or change an API endpoint in this TypeScript project with schema validation, authorization, safe errors, and tests. Use when creating a route handler, server action, or REST route.
---

# Add an API endpoint

Framework: svelte, sveltekit, vite. Find an existing endpoint and mirror its file layout, naming, and helpers before writing anything.

## Steps

1. **Location.** An API route is a `+server.ts` exporting one handler per method (`export const POST: RequestHandler = async ({ request, locals }) => ...`); a form action lives in `+page.server.ts`. Both are public endpoints, whatever the layout `load` checks. Shared server logic goes in `$lib/server/`.
2. **Validate input.** Parse the body, params, and query with a Zod schema before using them:
   ```ts
   const parsed = CreateItem.safeParse(await request.json())
   if (!parsed.success) error(400, 'invalid request')
   ```
   Never spread the raw body into a database call; pick fields from the parsed value.
3. **Authenticate and authorize** inside the handler (the user from `event.locals`, set in `hooks.server.ts`): the caller must be signed in *and* allowed to act on this resource (ownership or role). Return 404 for resources the caller may not see.
4. **Data access.** Use parameterized queries only.
5. **Errors.** Return a generic message and the right status (400, 401, 404, 409); log details server-side without secrets or personal data. Never return a stack trace or a database error.
6. **Response.** Return an explicit object with only the fields the client needs, never a whole database row.

## Tests

Cover success, invalid input (each required field missing), unauthenticated, another user's resource, and a downstream failure. Then run:

```sh
npm run lint
npm run check
npm test
```
