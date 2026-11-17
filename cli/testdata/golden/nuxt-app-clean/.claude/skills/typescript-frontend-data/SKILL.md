---
name: typescript-frontend-data
description: Handle state, data fetching, caching, mutations, and forms in this TypeScript frontend without waterfalls, duplicate requests, or stale UI. Use when loading or mutating server data, adding global or URL state, or building a form.
---

# State and data fetching

Framework: nuxt, vue. Find how the codebase already fetches and caches data (a query library, a typed API client, server loaders) and use that; never add a parallel mechanism.

## Choose the right home for state

| State | Where it lives |
| --- | --- |
| Server data | `useFetch`/`useAsyncData` with an explicit `key` (or the existing query cache) |
| Shareable view state (filters, tab, page) | The URL (`useRoute().query`) |
| Form input | The form library or local `ref`s |
| UI-only state (open, hover) | A local `ref` in the lowest component that needs it |
| Cross-cutting client state | A small Pinia store or `useState`, only when props cannot reach |

Never copy server data into a global store; that creates two sources of truth.

## Fetching

1. **No waterfalls.** Start independent requests together (`Promise.all`, parallel queries, several `useFetch` calls without awaiting each in turn). Fetch in the parent once instead of in every list item.
2. **One request per resource.** Reuse the query cache key; do not refetch data the page already has. Deduplicate by key, not by ad-hoc flags.
   During server rendering, load data with `useFetch`/`useAsyncData`, never a bare `$fetch` in `setup`, or the request runs again on the client.
3. **Typed and validated.** Responses go through the typed API client; validate untrusted shapes with Zod at the boundary.
4. **Cancel.** Abort in-flight requests when the component unmounts or the input changes (`AbortController`, or the query library's `signal`).
5. **States.** Render loading, empty, error (with retry), and success explicitly. Never show a blank screen on error.

## Mutations

- Disable the submit control while pending to prevent double submits; make the server endpoint idempotent anyway.
- After success, invalidate or update exactly the affected cache keys (`refreshNuxtData(key)` or the returned `refresh()`).
- Use optimistic updates only with a rollback on error.

## Forms

- Validate on the client for UX and on the server for safety, with the same schema when possible.
- Show field-level errors linked to their inputs (`aria-describedby`); keep the user's input on failure.

## Done when

Network tab shows no duplicate or sequential-but-independent requests, every async state is rendered, and tests cover success, error, and empty.
