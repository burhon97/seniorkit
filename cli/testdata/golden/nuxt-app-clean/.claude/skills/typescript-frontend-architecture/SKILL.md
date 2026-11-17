---
name: typescript-frontend-architecture
description: Design and build Vue components, composables, and feature modules in this TypeScript frontend the way a senior engineer would - single-file components with script setup, typed props, clear ownership. Use when creating or refactoring a component, composable, page, or feature folder.
---

# Frontend architecture

Framework: nuxt, vue. Before writing, find the closest existing feature and mirror its folder layout, naming, and the primitives it uses (design-system components, composables, API client). Never introduce a second way of doing something the codebase already does.

## Structure

- **Feature folders.** Group by feature (`features/billing/{components,composables,api,model}`), not by file type. A feature exposes a small public `index.ts`; other features import only from it.
- **Layers flow one way:** `pages/` and `layouts/` -> features -> shared UI and libs. Shared code never imports from a feature.
- **Server and client.** Code in `server/` runs only on the server; components, pages, and composables run on both. Never import from `server/` in them, and guard browser-only APIs with `onMounted` or `<ClientOnly>`.
- **Auto-imports** are the convention: do not add manual imports for Vue and Nuxt APIs or for `components/` and `composables/`.
- **Keep files small.** One component per `.vue` file; extract when a component passes ~150 lines or mixes data loading, state, and markup.

## Components

1. **Props are the contract.** Use `<script setup lang="ts">` with `defineProps<{...}>()` and `defineEmits<{...}>()`; no `any`, no Options API in new code. Prefer a `variant` union over many booleans; use slots for layout.
2. **One-way data flow.** Never mutate props; emit events or use `defineModel()` for two-way bindings.
3. **Presentational vs. container.** Data loading and mutations live in composables or pages; leaf components render props and emit events, so they are easy to test and reuse.
4. **Derive, don't sync.** Use `computed()` for derived values. Never copy props into `ref`s, and never use `watch` to keep two states in sync.
5. **Stable identity.** `v-for` always has a stable, unique `:key` (ids, never indexes for reorderable lists); never combine `v-if` and `v-for` on one element.
6. **Errors and loading.** Every async view has loading, empty, and error states; catch subtree failures with `onErrorCaptured` or `<NuxtErrorBoundary>`.

## Composables

- A composable does one thing and is named for it (`useInvoiceTotals`). It returns an object of refs, not a reactive object you would destructure.
- Call composables synchronously at the top of `setup`, never inside callbacks or after an `await`.
- Anything that subscribes, listens, or times out cleans up in `onScopeDispose`/`onUnmounted`.

## Done when

- The change reuses existing primitives, adds no cross-feature imports, and has tests for its behavior.
- Typecheck and lint pass:
```sh
pnpm typecheck
pnpm lint
```
