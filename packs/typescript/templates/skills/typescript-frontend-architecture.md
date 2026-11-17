---
name: typescript-frontend-architecture
description: {{if has "framework" "angular"}}Design and build Angular components, services, and feature folders in this TypeScript frontend the way a senior engineer would - standalone components, signals, typed inputs, clear ownership. Use when creating or refactoring a component, service, route, or feature folder.{{else if has "framework" "svelte"}}Design and build Svelte components, state modules, and feature folders in this TypeScript frontend the way a senior engineer would - Svelte 5 runes, typed props, clear ownership. Use when creating or refactoring a component, route, state module, or feature folder.{{else if has "framework" "vue"}}Design and build Vue components, composables, and feature modules in this TypeScript frontend the way a senior engineer would - single-file components with script setup, typed props, clear ownership. Use when creating or refactoring a component, composable, page, or feature folder.{{else}}Design and build React components, hooks, and feature modules in this TypeScript frontend the way a senior engineer would - composition over configuration, clear ownership, typed props. Use when creating or refactoring a component, hook, page, or feature folder.{{end}}
---

# Frontend architecture

Framework: {{facet "framework"}}. Before writing, find the closest existing feature and mirror its folder layout, naming, and the primitives it uses (design-system components, {{if has "framework" "angular"}}services{{else if has "framework" "svelte"}}state modules{{else if has "framework" "vue"}}composables{{else}}hooks{{end}}, API client). Never introduce a second way of doing something the codebase already does.

{{if has "framework" "angular"}}## Structure

- **Feature folders.** Group by feature (`features/billing/{components,data,models}`), not by file type. Lazy-load each feature's routes (`loadComponent`/`loadChildren`); other features import only its public `index.ts`.
- **Layers flow one way:** app shell and routes -> features -> shared UI and libs. Shared code never imports from a feature.
- **Standalone components.** No new `NgModule`s; import exactly what each component's template uses.
- **Keep files small.** One component per file; extract when a component passes ~150 lines or mixes data loading, state, and markup.

## Components

1. **Inputs are the contract.** Use `input()`/`input.required()` and `output()`; type them, no `any`. Prefer a `variant` union over many boolean inputs; use content projection (`<ng-content select>`) for layout.
2. **`ChangeDetectionStrategy.OnPush`** on every new component; state lives in signals so the view updates on its own.
3. **Presentational vs. container.** Routed or container components inject services and load data; leaf components take inputs and emit outputs, so they are easy to test and reuse.
4. **Derive, don't sync.** Use `computed()` for derived values; never copy inputs into writable signals or use `effect()` to keep two states in sync.
5. **Templates.** Built-in control flow (`@if`, `@for` with a stable `track` id, `@switch`); no heavy method calls in bindings; move logic into `computed()` or the component class.
6. **Errors and loading.** Every async view has loading, empty, and error states (`@defer` placeholders or explicit branches).

## Services and DI

- Inject with `inject()`. App-wide services use `providedIn: 'root'`; feature state is provided on the feature route.
- A service does one thing and is named for it (`InvoiceTotalsService`). Expose signals or observables, never mutable fields.
- Every subscription ends: prefer `toSignal()` or the `async` pipe; otherwise `takeUntilDestroyed()`. No nested `subscribe` calls; compose with RxJS operators.

{{else if has "framework" "svelte"}}## Structure

- **Feature folders.** Group by feature (`lib/features/billing/{components,state,api}`), not by file type. A feature exposes a small public `index.ts`; other features import only from it.
- **Layers flow one way:** {{if has "framework" "sveltekit"}}`routes/`{{else}}app and pages{{end}} -> features -> shared UI and libs (`$lib`). Shared code never imports from a feature.
{{- if has "framework" "sveltekit"}}
- **Server and universal code.** `+page.server.ts`, `+server.ts`, `hooks.server.ts`, and `$lib/server/` run only on the server; `+page.ts` and components run on both. Load data in `load` functions, not in `onMount`, and guard browser-only APIs with `browser` from `$app/environment`.
{{- end}}
- **Keep files small.** One component per `.svelte` file; extract when a component passes ~150 lines or mixes data loading, state, and markup.

## Components

1. **Props are the contract.** Svelte 5 runes only in new code: `let { title, onsave }: Props = $props()` with a typed `Props`; no `export let`, no `any`. Prefer a `variant` union over many booleans; use snippets (`{#snippet}`, `{@render}`) for layout.
2. **One-way data flow.** Never mutate props; raise events through callback props (`onsave`) or use `$bindable()` deliberately for two-way bindings.
3. **Presentational vs. container.** Data loading and mutations live in {{if has "framework" "sveltekit"}}`load` functions, form actions, or {{end}}state modules; leaf components render props and call callbacks, so they are easy to test and reuse.
4. **Derive, don't sync.** Use `$derived` for computed values. Never copy props into `$state`, and never use `$effect` to keep two states in sync; `$effect` is for side effects on the outside world.
5. **Stable identity.** Key every `{#each}` that can reorder (`{#each items as item (item.id)}`).
6. **Errors and loading.** Every async view has loading, empty, and error states (`{#await}`{{if has "framework" "sveltekit"}}, `+error.svelte`{{end}}); catch subtree failures with `<svelte:boundary>`.

## Shared state

- Share state through a `.svelte.ts` module that exports `$state` objects or a class with `$state` fields, or through context (`setContext`/`getContext`){{if has "framework" "sveltekit"}}; never module-level state that holds per-user data on the server, where it leaks between requests{{end}}.
- A state module does one thing and is named for it (`invoiceTotals.svelte.ts`).
- `$effect` that subscribes, listens, or times out returns a cleanup function.

{{else if has "framework" "vue"}}## Structure

- **Feature folders.** Group by feature (`features/billing/{components,composables,api,model}`), not by file type. A feature exposes a small public `index.ts`; other features import only from it.
- **Layers flow one way:** {{if has "framework" "nuxt"}}`pages/` and `layouts/`{{else}}app and pages{{end}} -> features -> shared UI and libs. Shared code never imports from a feature.
{{- if has "framework" "nuxt"}}
- **Server and client.** Code in `server/` runs only on the server; components, pages, and composables run on both. Never import from `server/` in them, and guard browser-only APIs with `onMounted` or `<ClientOnly>`.
- **Auto-imports** are the convention: do not add manual imports for Vue and Nuxt APIs or for `components/` and `composables/`.
{{- end}}
- **Keep files small.** One component per `.vue` file; extract when a component passes ~150 lines or mixes data loading, state, and markup.

## Components

1. **Props are the contract.** Use `<script setup lang="ts">` with `defineProps<{...}>()` and `defineEmits<{...}>()`; no `any`, no Options API in new code. Prefer a `variant` union over many booleans; use slots for layout.
2. **One-way data flow.** Never mutate props; emit events or use `defineModel()` for two-way bindings.
3. **Presentational vs. container.** Data loading and mutations live in composables or pages; leaf components render props and emit events, so they are easy to test and reuse.
4. **Derive, don't sync.** Use `computed()` for derived values. Never copy props into `ref`s, and never use `watch` to keep two states in sync.
5. **Stable identity.** `v-for` always has a stable, unique `:key` (ids, never indexes for reorderable lists); never combine `v-if` and `v-for` on one element.
6. **Errors and loading.** Every async view has loading, empty, and error states; catch subtree failures with `onErrorCaptured`{{if has "framework" "nuxt"}} or `<NuxtErrorBoundary>`{{end}}.

## Composables

- A composable does one thing and is named for it (`useInvoiceTotals`). It returns an object of refs, not a reactive object you would destructure.
- Call composables synchronously at the top of `setup`, never inside callbacks or after an `await`.
- Anything that subscribes, listens, or times out cleans up in `onScopeDispose`/`onUnmounted`.

{{else}}## Structure

- **Feature folders.** Group by feature (`features/billing/{components,hooks,api,model}`), not by file type. A feature exposes a small public `index.ts`; other features import only from it.
- **Layers flow one way:** app/pages -> features -> shared UI and libs. Shared code never imports from a feature.
{{- if has "framework" "next"}}
- **Server first.** Components are Server Components by default. Add `"use client"` only to the leaf that needs state, effects, or browser APIs, and pass serializable props into it. Never import server-only modules into a client component.
{{- end}}
- **Keep files small.** One exported component per file; extract when a component passes ~150 lines or mixes data loading, state, and markup.

## Components

1. **Props are the contract.** Type them explicitly (`type Props = {...}`), no `any`, no `React.FC`. Prefer a few semantic props over many booleans; when variants multiply, use a `variant` union or composition (`<Card><Card.Header/></Card>`).
2. **Composition over configuration.** Accept `children` or slots instead of adding a prop for every layout tweak.
3. **Presentational vs. container.** Data loading and mutations live in hooks or containers; leaf components render props and raise events (`onSave`), so they are easy to test and reuse.
4. **Derive, don't sync.** Compute values from props and state during render. Never copy props into state, and never use `useEffect` to keep two states in sync.
5. **Stable identity.** Use stable, unique `key`s (ids, never array indexes for reorderable lists). Define components at module level, never inside another component.
6. **Errors and loading.** Every async view has loading, empty, and error states; wrap risky subtrees in an error boundary.

## Hooks

- A custom hook does one thing and is named for it (`useInvoiceTotals`). It returns a typed object, not a positional tuple, once it has more than two values.
- Follow the rules of hooks; keep effect dependency arrays complete instead of disabling the lint rule.
- An effect that subscribes or fetches must clean up (unsubscribe, `AbortController`).

{{end}}## Done when

- The change reuses existing primitives, adds no cross-feature imports, and has tests for its behavior.
- Typecheck and lint pass:
```sh
{{if has "script" "typecheck"}}{{run "typecheck"}}{{else if has "script" "type-check"}}{{run "type-check"}}{{else if and (has "script" "check") (has "typechecker" "svelte-check") (not (has "typechecker" "vue-tsc"))}}{{run "check"}}{{else if and (has "typechecker" "svelte-check") (not (has "typechecker" "vue-tsc"))}}npx --no-install svelte-check{{else}}npx --no-install {{if has "typechecker" "vue-tsc"}}vue-tsc{{if has "tsconfig" "solution"}} -b{{end}}{{else if has "framework" "angular"}}ngc -p tsconfig.app.json{{else}}tsc{{if has "tsconfig" "solution"}} -b{{end}}{{end}} --noEmit{{end}}
{{if has "script" "lint"}}{{run "lint"}}{{end}}
```
