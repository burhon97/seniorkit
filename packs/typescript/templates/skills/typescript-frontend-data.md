---
name: typescript-frontend-data
description: Handle state, data fetching, caching, mutations, and forms in this TypeScript frontend without waterfalls, duplicate requests, or stale UI. Use when loading or mutating server data, adding global or URL state, or building a form.
---

# State and data fetching

Framework: {{facet "framework"}}. Find how the codebase already fetches and caches data (a query library, a typed API client, server loaders) and use that; never add a parallel mechanism.

## Choose the right home for state

| State | Where it lives |
| --- | --- |
{{- if has "framework" "angular"}}
| Server data | A service that calls `HttpClient` (or `httpResource()`), exposed as signals; components never call `HttpClient` directly |
| Shareable view state (filters, tab, page) | The URL (query params, read with `withComponentInputBinding` or `ActivatedRoute`) |
| Form input | Reactive forms (`FormGroup` with typed controls) |
| UI-only state (open, hover) | A `signal()` in the lowest component that needs it |
| Cross-cutting client state | A `providedIn: 'root'` service holding signals, only when inputs cannot reach |
{{- else if has "framework" "svelte"}}
| Server data | {{if has "framework" "sveltekit"}}`load` in `+page.server.ts` (server-only) or `+page.ts` (universal), read through the `data` prop{{else}}The existing query cache (e.g. TanStack Query for Svelte) keyed by resource and params{{end}} |
| Shareable view state (filters, tab, page) | The URL ({{if has "framework" "sveltekit"}}`page.url.searchParams` from `$app/state`, updated with `goto`{{else}}search params{{end}}) |
| Form input | {{if has "framework" "sveltekit"}}Form actions with `use:enhance`, or {{end}}local `$state` |
| UI-only state (open, hover) | A local `$state` in the lowest component that needs it |
| Cross-cutting client state | A `.svelte.ts` module or context, only when props cannot reach |
{{- else if has "framework" "vue"}}
| Server data | {{if has "framework" "nuxt"}}`useFetch`/`useAsyncData` with an explicit `key` (or the existing query cache){{else}}The existing query cache (e.g. TanStack Query for Vue) keyed by resource and params{{end}} |
| Shareable view state (filters, tab, page) | The URL (`useRoute().query`) |
| Form input | The form library or local `ref`s |
| UI-only state (open, hover) | A local `ref` in the lowest component that needs it |
| Cross-cutting client state | A small Pinia store{{if has "framework" "nuxt"}} or `useState`{{end}}, only when props cannot reach |
{{- else}}
| Server data | {{if has "framework" "next"}}Server Components / route loaders, or the existing query cache on the client{{else}}The existing query cache (e.g. TanStack Query) keyed by resource and params{{end}} |
| Shareable view state (filters, tab, page) | The URL (search params) |
| Form input | The form library or local component state |
| UI-only state (open, hover) | Local `useState` in the lowest component that needs it |
| Cross-cutting client state | A small context or store, only when props cannot reach |
{{- end}}

Never copy server data into a global store; that creates two sources of truth.

## Fetching

1. **No waterfalls.** Start independent requests together (`Promise.all`, parallel queries{{if has "framework" "next"}}, parallel `await`s in a Server Component{{else if has "framework" "nuxt"}}, several `useFetch` calls without awaiting each in turn{{else if has "framework" "sveltekit"}}, `Promise.all` inside one `load`, or return promises from `load` to stream them{{else if has "framework" "angular"}}, `forkJoin`/`combineLatest`{{end}}). Fetch in the parent once instead of in every list item.
2. **One request per resource.** Reuse the {{if has "framework" "angular"}}service's cached signal or `shareReplay`{{else}}query cache key{{end}}; do not refetch data the page already has. Deduplicate by key, not by ad-hoc flags.
{{- if has "framework" "sveltekit"}}
   Inside `load`, use the `fetch` it receives (it dedupes server-rendered requests and forwards cookies), never the global `fetch`.
{{- end}}
{{- if has "framework" "nuxt"}}
   During server rendering, load data with `useFetch`/`useAsyncData`, never a bare `$fetch` in `setup`, or the request runs again on the client.
{{- end}}
3. **Typed and validated.** Responses go through the typed API client; validate untrusted shapes{{if has "validation" "zod"}} with Zod{{end}} at the boundary.
4. **Cancel.** Abort in-flight requests when the component unmounts or the input changes ({{if has "framework" "angular"}}`switchMap`, `takeUntilDestroyed`{{else}}`AbortController`, or the query library's `signal`{{end}}).
5. **States.** Render loading, empty, error (with retry), and success explicitly. Never show a blank screen on error.

## Mutations

- Disable the submit control while pending to prevent double submits; make the server endpoint idempotent anyway.
- After success, invalidate or update exactly the affected cache keys{{if has "framework" "next"}} (or `revalidatePath`/`revalidateTag` in a Server Action){{else if has "framework" "nuxt"}} (`refreshNuxtData(key)` or the returned `refresh()`){{else if has "framework" "sveltekit"}} (form actions rerun `load` on their own; elsewhere `invalidate(url)`){{end}}.
- Use optimistic updates only with a rollback on error.

## Forms

- Validate on the client for UX and on the server for safety, with the same schema when possible.
- Show field-level errors linked to their inputs (`aria-describedby`); keep the user's input on failure.

## Done when

Network tab shows no duplicate or sequential-but-independent requests, every async state is rendered, and tests cover success, error, and empty.
