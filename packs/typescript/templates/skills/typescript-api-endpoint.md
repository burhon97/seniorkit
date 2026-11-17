---
name: typescript-api-endpoint
description: Add or change an API endpoint in this TypeScript project with schema validation, authorization, safe errors, and tests. Use when creating a route handler, server action, or REST route.
---

# Add an API endpoint

Framework: {{facet "framework"}}. Find an existing endpoint and mirror its file layout, naming, and helpers before writing anything.

## Steps

{{- if has "framework" "next"}}

1. **Location.** A Route Handler lives in `app/**/route.ts` and exports one function per method (`export async function POST(req: Request)`). A Server Action is an `async` function in a `"use server"` module. Both are public endpoints.
{{- else if has "framework" "nuxt"}}

1. **Location.** A server route lives in `server/api/` and is named for its method (`server/api/items.post.ts`, `server/api/items/[id].get.ts`); it exports `defineEventHandler`. Shared logic goes in `server/utils/`. Every route is a public endpoint.
{{- else if has "framework" "sveltekit"}}

1. **Location.** An API route is a `+server.ts` exporting one handler per method (`export const POST: RequestHandler = async ({ request, locals }) => ...`); a form action lives in `+page.server.ts`. Both are public endpoints, whatever the layout `load` checks. Shared server logic goes in `$lib/server/`.
{{- else if has "framework" "nestjs"}}

1. **Location.** Add the route to the feature's controller (`@Controller('items')`, `@Post()`), keep the method thin, and put the logic in the feature's service, injected through the constructor. Register new controllers and providers in the feature module.
{{- else}}

1. **Location.** Register the route next to similar ones in the existing router module; keep the handler thin and move logic into a service function.
{{- end}}
2. **Validate input.** {{if has "framework" "nestjs"}}Type the body, params, and query with DTO classes; the global `ValidationPipe({ whitelist: true, forbidNonWhitelisted: true, transform: true })` checks them before your code runs:{{else}}Parse the body, params, and query with a {{if has "validation" "valibot"}}Valibot{{else}}Zod{{end}} schema before using them:{{end}}
   ```ts
{{- if has "framework" "nestjs"}}
   export class CreateItemDto {
     @IsString() @Length(1, 200) title: string
   }
   @Post() create(@Body() dto: CreateItemDto, @Req() req: AuthedRequest) { return this.items.create(req.user.id, dto) }
{{- else if has "framework" "sveltekit"}}
   const parsed = CreateItem.safeParse(await request.json())
   if (!parsed.success) error(400, 'invalid request')
{{- else if has "framework" "nuxt"}}
   const body = await readValidatedBody(event, {{if has "validation" "valibot"}}v.parser(CreateItem){{else}}CreateItem.parse{{end}})
   // invalid input throws, and h3 answers 400; use getValidatedQuery and getValidatedRouterParams the same way
{{- else if has "validation" "valibot"}}
   const result = v.safeParse(CreateItem, await req.json())
   if (!result.success) return Response.json({ error: 'invalid request' }, { status: 400 })
{{- else}}
   const parsed = CreateItem.safeParse(await req.json())
   if (!parsed.success) return Response.json({ error: 'invalid request' }, { status: 400 })
{{- end}}
   ```
   Never spread the raw body into a database call; pick fields from the parsed value.
3. **Authenticate and authorize** inside the handler{{if has "auth" "next-auth"}} (`const session = await auth()`){{else if has "framework" "nestjs"}} (a guard with `@UseGuards`, then an ownership check in the service){{else if has "framework" "sveltekit"}} (the user from `event.locals`, set in `hooks.server.ts`){{end}}: the caller must be signed in *and* allowed to act on this resource (ownership or role). Return 404 for resources the caller may not see.
4. **Data access.**{{if has "orm" "prisma"}} Use the shared Prisma client and its query API; scope queries by the owner (`where: { id, userId: session.user.id }`).{{else if has "orm" "drizzle"}} Use the Drizzle query builder; scope queries by the owner (`and(eq(items.id, id), eq(items.userId, userId))`).{{else}} Use parameterized queries only.{{end}}
5. **Errors.** Return a generic message and the right status (400, 401, 404, 409); log details server-side without secrets or personal data. Never return a stack trace or a database error.
6. **Response.** Return an explicit object with only the fields the client needs, never a whole database row.

## Tests

Cover success, invalid input (each required field missing), unauthenticated, another user's resource, and a downstream failure. Then run:

```sh
{{if has "script" "lint"}}{{run "lint"}}
{{end}}{{if has "script" "typecheck"}}{{run "typecheck"}}{{else if has "script" "type-check"}}{{run "type-check"}}{{else if and (has "script" "check") (has "typechecker" "svelte-check") (not (has "typechecker" "vue-tsc"))}}{{run "check"}}{{else if and (has "typechecker" "svelte-check") (not (has "typechecker" "vue-tsc"))}}npx --no-install svelte-check{{else}}npx --no-install {{if has "typechecker" "vue-tsc"}}vue-tsc{{if has "tsconfig" "solution"}} -b{{end}}{{else if has "framework" "angular"}}ngc -p tsconfig.app.json{{else}}tsc{{if has "tsconfig" "solution"}} -b{{end}}{{end}} --noEmit{{end}}
{{if has "script" "test"}}{{run "test"}}{{end}}
```
