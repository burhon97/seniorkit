# ADR-0031: GraphQL add-on pack

- Status: accepted
- Date: 2026-11-18

## Context

GraphQL APIs are built in every backend language and consumed by frontends in several clients. Their risks are specific to GraphQL: a single nested query can load the whole database, introspection and GraphiQL hand out the API map, batching bypasses rate limits, and authorization at the HTTP endpoint misses nested fields. Schemas are public contracts that break clients when a field changes in place. No pack covered any of this.

## Decision

- **An add-on pack** (ADR 0027): it applies on `.graphql`, `.graphqls`, or `.gql` files, or a GraphQL server or client library in any manifest (`package.json`, Python requirements, `go.mod`, Maven and Gradle files, `.csproj`, `Cargo.toml`, `composer.json`). Manifests are matched at any depth (`**/package.json`): GraphQL apps often sit in `server/` and `client/` folders that are not workspaces (Apollo's fullstack tutorial).
- **Facets:** `graphql_server` (apollo, yoga, nestjs, mercurius, graphql-http, strawberry, graphene, ariadne, gqlgen, spring-graphql, hotchocolate, async-graphql, lighthouse), `graphql_client` (apollo-client, urql, relay, graphql-request), `graphql_codegen`, and `lint: graphql-eslint`. Python libraries are matched in inline dependency lists too (`dependencies = ["strawberry-graphql>=0.330"]`).
- **Add-on skills can name a side.** An add-on has no sides of its own, but its skill may name any side: `graphql-schema` and `graphql-server` go to backend agents, `graphql-client` to frontend agents, and all three to the generic agents of a project without detected sides.
- **No pre-commit step.** Code Generator's `--check` and schema diffing need the schema source, which is often a running server or a registry; the rules tell the agents to regenerate types and check for breaking changes instead.
- **Checks (8).** The depth-limit check is file-absent: it looks for any depth or cost limiter across the server languages (graphql-armor, graphql-depth-limit, `QueryDepthLimiter`, `FixedComplexityLimit`, Spring's `MaxQueryDepthInstrumentation`, Hot Chocolate's `MaxAllowedExecutionDepth`). Introspection and GraphiQL findings are low, and examples (`examples/`, gqlgen's `_examples/`) are skipped: federation subgraphs behind a router enable introspection on purpose (Spotify showcase). Interpolated queries are reported only for an argument value built with `${...}` inside a template literal that reads as GraphQL, so fragment interpolation (`${OrderFields}`) is not reported.
- **Release gate.** SC31 selects fixtures with an Apollo server and requires at least 6 GraphQL issue types.

## Consequences

- Library repositories (gqlgen, Strawberry Django) are reported for introspection or a missing depth limit in their own handlers and examples; the findings are low or medium and explain the production setting.
- Saleor, which limits query cost, has no GraphQL findings; the fullstack tutorial and NestJS starter are reported for having no depth limit.
