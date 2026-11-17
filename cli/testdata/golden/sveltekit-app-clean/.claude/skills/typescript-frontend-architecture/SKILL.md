---
name: typescript-frontend-architecture
description: Design and build Svelte components, state modules, and feature folders in this TypeScript frontend the way a senior engineer would - Svelte 5 runes, typed props, clear ownership. Use when creating or refactoring a component, route, state module, or feature folder.
---

# Frontend architecture

Framework: svelte, sveltekit, vite. Before writing, find the closest existing feature and mirror its folder layout, naming, and the primitives it uses (design-system components, state modules, API client). Never introduce a second way of doing something the codebase already does.

## Structure

- **Feature folders.** Group by feature (`lib/features/billing/{components,state,api}`), not by file type. A feature exposes a small public `index.ts`; other features import only from it.
- **Layers flow one way:** `routes/` -> features -> shared UI and libs (`$lib`). Shared code never imports from a feature.
- **Server and universal code.** `+page.server.ts`, `+server.ts`, `hooks.server.ts`, and `$lib/server/` run only on the server; `+page.ts` and components run on both. Load data in `load` functions, not in `onMount`, and guard browser-only APIs with `browser` from `$app/environment`.
- **Keep files small.** One component per `.svelte` file; extract when a component passes ~150 lines or mixes data loading, state, and markup.

## Components

1. **Props are the contract.** Svelte 5 runes only in new code: `let { title, onsave }: Props = $props()` with a typed `Props`; no `export let`, no `any`. Prefer a `variant` union over many booleans; use snippets (`{#snippet}`, `{@render}`) for layout.
2. **One-way data flow.** Never mutate props; raise events through callback props (`onsave`) or use `$bindable()` deliberately for two-way bindings.
3. **Presentational vs. container.** Data loading and mutations live in `load` functions, form actions, or state modules; leaf components render props and call callbacks, so they are easy to test and reuse.
4. **Derive, don't sync.** Use `$derived` for computed values. Never copy props into `$state`, and never use `$effect` to keep two states in sync; `$effect` is for side effects on the outside world.
5. **Stable identity.** Key every `{#each}` that can reorder (`{#each items as item (item.id)}`).
6. **Errors and loading.** Every async view has loading, empty, and error states (`{#await}`, `+error.svelte`); catch subtree failures with `<svelte:boundary>`.

## Shared state

- Share state through a `.svelte.ts` module that exports `$state` objects or a class with `$state` fields, or through context (`setContext`/`getContext`); never module-level state that holds per-user data on the server, where it leaks between requests.
- A state module does one thing and is named for it (`invoiceTotals.svelte.ts`).
- `$effect` that subscribes, listens, or times out returns a cleanup function.

## Done when

- The change reuses existing primitives, adds no cross-feature imports, and has tests for its behavior.
- Typecheck and lint pass:
```sh
npm run check
npm run lint
```
