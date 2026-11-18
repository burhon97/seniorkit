<!-- seniorkit:begin id=intro hash=376a47bf52b8 -->
# AGENTS.md

Project guidance for AI coding agents. Blocks between `seniorkit` markers are managed by
SeniorKit (`seniorkit update`); add your own rules outside them and they are kept.
<!-- seniorkit:end id=intro -->

<!-- seniorkit:begin id=communication hash=7f01d9ae4564 -->
## Communication

- Keep replies short and clear: lead with the result, then only what the user needs to decide or do.
- Use plain words; explain any technical term in a few words. No filler, and do not repeat the question or earlier answers.
- Prefer a short list or table over long paragraphs; show code or command output only when it matters.
<!-- seniorkit:end id=communication -->

<!-- seniorkit:begin id=stack hash=5a8dad3b910a -->
## Stack

- GraphQL API (apollo); types from GraphQL Code Generator.
<!-- seniorkit:end id=stack -->

<!-- seniorkit:begin id=commands hash=65135c9a7e4b -->
## Commands

- After changing the schema or an operation, regenerate types: `npx graphql-codegen` (check with `npx graphql-codegen --check`).
- Test: `npm test`
- Lint: `npm run lint`
- Typecheck: `npx --no-install tsc --noEmit`
- Build: `npm run build`
- Before calling a task done, run the lint, typecheck, and test commands above and fix every failure.
<!-- seniorkit:end id=commands -->

<!-- seniorkit:begin id=architecture hash=631e7d875c65 -->
## Architecture

- Design the schema for clients: domain names, not tables; non-null only where always present; one input type per mutation and a payload type back; cursor connections (`first`/`after`) for any list that can grow.
- Evolve the schema without breaking clients: add fields and types, mark old ones `@deprecated(reason: ...)`, and remove them only after clients stop using them; never change a field's type or nullability in place.
- Keep resolvers thin (business logic in services) and batch data loading with DataLoader (or the framework's batch loaders) so a list of N items never makes N+1 queries.
- Keep TypeScript strict: no `any`, `@ts-ignore`, or non-null `!` to silence errors; fix the types instead.
- Match the existing folder structure, naming, and patterns before introducing new ones; keep modules small and focused.
- Ask before adding a dependency; prefer the platform and the libraries already in `package.json`.
<!-- seniorkit:end id=architecture -->

<!-- seniorkit:begin id=security hash=83ff311e480a -->
## Security

- Authorize in resolvers or the services they call, per object and field, not only at the HTTP endpoint; nested fields reach data the top-level query did not.
- Never expose the API without depth and complexity limits, a timeout, and capped list sizes, or with introspection, GraphiQL, and stack traces turned on in production.
- Never build a GraphQL document by pasting values into the query string; pass them as variables.
- Validate every external input at the boundary with a schema library (add Zod); never trust request data.
- Never hardcode secrets, tokens, or connection strings; read them from env and add new variables to `.env.example`.
- Return generic error messages to clients; log details server-side without secrets or personal data.
<!-- seniorkit:end id=security -->

<!-- seniorkit:begin id=testing hash=e57971c1f47a -->
## Testing

- Test operations end to end against the schema (queries, mutations, and their errors), including an unauthorized caller and a query that exceeds the depth limit.
- Add or update Vitest tests for every behavior change, following the existing test file locations.
- Test the rejection path of every validated input and every authorization check, not only the happy path.
<!-- seniorkit:end id=testing -->
