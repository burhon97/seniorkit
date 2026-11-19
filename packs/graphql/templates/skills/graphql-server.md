---
name: graphql-server
description: Build and review GraphQL resolvers and server setup{{if facet "graphql_server"}} ({{facet "graphql_server"}}){{end}} - thin resolvers, DataLoader batching against N+1 queries, per-field authorization, depth and complexity limits, error masking, and production settings. Use when adding or changing resolvers, the server configuration, or reviewing GraphQL security.
---

# GraphQL server

A single GraphQL request can touch every resolver in the schema. Design for the worst query a client can send, not the one the frontend sends today.

## Resolvers

1. **Thin:** parse arguments, call a service, map the result. Business rules and authorization live in the service layer, shared with any REST or job code.
2. **Batch every lookup by key** with DataLoader (or the framework's equivalent: Strawberry/Graphene DataLoader, gqlgen dataloaden, Spring `@BatchMapping`, Hot Chocolate data loaders). One loader instance per request, never shared across users.
3. **Authorization per object and field:** check that the caller may see *this* order inside the resolver or service, not only that they are logged in. Nested fields (`order.customer.paymentMethods`) are entry points too.
4. **Errors:** expected failures are data (payload `errors` or result unions); unexpected ones are logged with context and returned as a generic message with an error code. No stack traces or exception messages to clients.

## Server limits (production)

- **Depth** (around 10) and **complexity/cost** limits{{if has "graphql_server" "apollo"}} (graphql-armor or graphql-depth-limit plugins){{else if has "graphql_server" "yoga"}} (`@escape.tech/graphql-armor` plugins){{else if has "graphql_server" "strawberry"}} (`QueryDepthLimiter`, `MaxTokensLimiter`){{else if has "graphql_server" "gqlgen"}} (`extension.FixedComplexityLimit`){{else if has "graphql_server" "spring-graphql"}} (`MaxQueryDepthInstrumentation`, `MaxQueryComplexityInstrumentation`){{else if has "graphql_server" "hotchocolate"}} (`MaxAllowedExecutionDepth`, cost analysis){{end}}.
- A cap on `first`/`last` arguments, a request timeout, and a body size limit.
- Introspection, GraphiQL/Playground, and debug errors only outside production.
- Batching off or capped; aliases and repeated fields limited (graphql-armor `maxAliases`).
- CSRF protection on (Apollo `csrfPrevention`, or require a non-simple content type); cookies `SameSite`.
- Persisted or trusted documents for first-party clients when the API is not public.

## Tests

- Execute real operations against the schema (not resolvers in isolation): a happy path, a validation error, an unauthorized caller, another user's object, and a query over the depth limit.
- Assert the number of database queries for a list query stays constant as the list grows (no N+1).
