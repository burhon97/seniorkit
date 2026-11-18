---
name: graphql-client
description: Write and review GraphQL client code{{if facet "graphql_client"}} ({{facet "graphql_client"}}){{end}} - colocated fragments, variables, generated types, cache identity and updates, loading and error states, and pagination. Use when adding or changing a query, mutation, or subscription in the frontend, or reviewing one.
---

# GraphQL in the client

## Rules

1. **Colocate fragments** with the component that renders the data, and compose them into the page's query; a component never relies on fields another component asked for.
2. **Variables, never string building:** `query Order($id: ID!) { order(id: $id) { ...OrderSummary } }` with `variables: { id }`.
3. **Named operations** (`query OrderPage`), one per screen or widget, so server logs and tools can tell them apart.
4. **Generated types** for every operation{{if has "graphql_codegen" "graphql-codegen"}} (`npx graphql-codegen` after each change; use the typed document nodes){{end}}; no hand-written response types.
5. **Cache identity:** select `id` (and `__typename`) on every object so the normalized cache merges updates; after a mutation, return the changed object or update the cache explicitly{{if has "graphql_client" "apollo-client"}} (`update`, `cache.modify`, or `refetchQueries` as a last resort){{end}}.
6. **States:** render loading, error, and empty states for every operation; show partial data when the server returns `data` with `errors`.
7. **Pagination:** cursor-based (`first`/`after`) with the client's pagination helpers{{if has "graphql_client" "apollo-client"}} (`relayStylePagination` type policy){{else if has "graphql_client" "relay"}} (`usePaginationFragment`){{end}}.
8. **Over-fetching:** ask only for the fields the component renders; never select a whole object "just in case".

## Tests

Mock at the network level (MSW or the client's mocked provider) with responses typed by the generated types; cover loading, error, empty, and a mutation's cache update.
