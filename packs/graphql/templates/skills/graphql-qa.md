---
name: graphql-qa
description: QA-test this GraphQL API{{if facet "graphql_server"}} ({{facet "graphql_server"}}){{end}} as a running server - start it, then send real queries and mutations for success, validation, auth, query limits, error masking, and concurrency. Use when QA-testing a resolver, a mutation, or the whole API before a release.
---

# GraphQL API QA

## Start the server

Start it with the project's own dev or start command (from the manifest, README, or CI; load `stack-discovery` if unsure) in the background, against a local or test database only. If the port is taken (`lsof -i :<port>`), use a free one; never stop a process you did not start. Find the endpoint (often `/graphql`), set `URL` to it, and stop the server when you finish. Read the schema files (or the code-first type definitions) for every query and mutation to test.

```sh
curl -s -i "$URL" -H 'content-type: application/json' \
  -d '{"query":"query($id: ID!) { node(id: $id) { id } }","variables":{"id":"1"}}'
```

Check the HTTP status, `data`, and `errors` of every response. Servers following GraphQL over HTTP with `application/graphql-response+json` return 4xx for requests that fail validation; with `application/json`, errors come with status 200. Note which one this server uses and expect it consistently.

## Operation matrix

| Case | Expect |
| --- | --- |
| Valid query or mutation | `data` with exactly the requested fields, no `errors` |
| Syntax error, unknown field, wrong argument type, missing variable | A validation error in `errors`, resolvers not run, nothing saved |
| Invalid input (empty, too long, out of range) | A field-level error, nothing saved |
| No token, expired or tampered token | An authentication error, no data |
| Another user's object by id, or through a nested field | No data for that object; checked per field, not only at the top |
| Deeply nested query (10+ levels), 100 aliases of one field, a huge list `first:` | Rejected by depth, cost, or page limits; the server stays responsive |
| Batched array of operations | Limited or rejected if the server does not need batching |
| Mutation sent twice, or 20 in parallel | No duplicates, no 500s |
| `GET` mutation, or a multipart request without the CSRF prevention header | Rejected |

## Also check

- Introspection and the IDE playground are off in production, or deliberately public.
- Error messages are masked: no stack traces, SQL, file paths, or internal ids in `errors` or `extensions`.
- N+1 queries: query a list with a nested field and watch the database log for one query per item.
- Run the project's existing tests and report failures.

## Evidence

For each bug, record the exact query, its variables, the headers sent, the status, and the full response.
