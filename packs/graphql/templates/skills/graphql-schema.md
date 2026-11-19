---
name: graphql-schema
description: Design and evolve a GraphQL schema{{if facet "graphql_server"}} ({{facet "graphql_server"}}){{end}} - naming, nullability, input and payload types, cursor pagination, errors as data, interfaces and unions, and deprecation without breaking clients. Use when adding or changing types, fields, queries, or mutations, or reviewing a schema change.
---

# GraphQL schema design

The schema is a public contract: clients you do not control depend on every field. Mirror the existing naming and conventions, and prefer adding to changing.

## Shape

```graphql
type Query {
  order(id: ID!): Order
  orders(first: Int = 20, after: String, filter: OrderFilter): OrderConnection!
}

type Mutation {
  cancelOrder(input: CancelOrderInput!): CancelOrderPayload!
}

input CancelOrderInput { orderId: ID!, reason: String }

type CancelOrderPayload {
  order: Order
  errors: [UserError!]!
}

type UserError { field: [String!], message: String!, code: ErrorCode! }

type OrderConnection { edges: [OrderEdge!]!, pageInfo: PageInfo!, totalCount: Int }
type OrderEdge { cursor: String!, node: Order! }
```

## Rules

1. **Names from the domain**, not the database: `Order.customer`, not `order.customer_id`. Types `PascalCase`, fields and arguments `camelCase`, enum values `SCREAMING_SNAKE_CASE`.
2. **Nullability:** non-null (`!`) only when the field is always there, even when a backing service fails; a nullable field lets the rest of the response survive an error.
3. **Mutations:** one per user action (`cancelOrder`, not `updateOrder(status:)`), a single `input` argument, and a payload type that returns the changed object plus expected errors (`UserError`, or a union of result types).
4. **Lists that can grow** are cursor connections (`first`/`after`, `pageInfo`) with a server-side maximum for `first`; plain lists only for small, bounded sets.
5. **IDs** are opaque `ID!` values (global IDs if the project uses the Node interface); never expose sequential database IDs as meaning.
6. **Interfaces and unions** for things that share fields or results that can be one of several types; enums for closed sets.
7. **Descriptions** (`"""..."""`) on every type and non-obvious field; they are the API docs.
8. **Evolve, don't break:** add fields and types freely; deprecate with `@deprecated(reason: "Use fullName.")`, watch field usage, and remove only when unused. Never rename, retype, or make a field nullable/non-null in place.

## Before you finish

- [ ] No breaking change (compare with the previous schema: `graphql-inspector diff` or the server's schema check).
- [ ] New lists paginated and capped; new mutations return a payload type.
{{- if has "graphql_codegen" "graphql-codegen"}}
- [ ] Types regenerated (`npx graphql-codegen`).
{{- end}}
