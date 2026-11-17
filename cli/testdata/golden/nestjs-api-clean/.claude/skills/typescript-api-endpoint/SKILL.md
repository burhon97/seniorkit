---
name: typescript-api-endpoint
description: Add or change an API endpoint in this TypeScript project with schema validation, authorization, safe errors, and tests. Use when creating a route handler, server action, or REST route.
---

# Add an API endpoint

Framework: nestjs. Find an existing endpoint and mirror its file layout, naming, and helpers before writing anything.

## Steps

1. **Location.** Add the route to the feature's controller (`@Controller('items')`, `@Post()`), keep the method thin, and put the logic in the feature's service, injected through the constructor. Register new controllers and providers in the feature module.
2. **Validate input.** Type the body, params, and query with DTO classes; the global `ValidationPipe({ whitelist: true, forbidNonWhitelisted: true, transform: true })` checks them before your code runs:
   ```ts
   export class CreateItemDto {
     @IsString() @Length(1, 200) title: string
   }
   @Post() create(@Body() dto: CreateItemDto, @Req() req: AuthedRequest) { return this.items.create(req.user.id, dto) }
   ```
   Never spread the raw body into a database call; pick fields from the parsed value.
3. **Authenticate and authorize** inside the handler (a guard with `@UseGuards`, then an ownership check in the service): the caller must be signed in *and* allowed to act on this resource (ownership or role). Return 404 for resources the caller may not see.
4. **Data access.** Use parameterized queries only.
5. **Errors.** Return a generic message and the right status (400, 401, 404, 409); log details server-side without secrets or personal data. Never return a stack trace or a database error.
6. **Response.** Return an explicit object with only the fields the client needs, never a whole database row.

## Tests

Cover success, invalid input (each required field missing), unauthenticated, another user's resource, and a downstream failure. Then run:

```sh
npm run lint
npx --no-install tsc --noEmit
npm test
```
