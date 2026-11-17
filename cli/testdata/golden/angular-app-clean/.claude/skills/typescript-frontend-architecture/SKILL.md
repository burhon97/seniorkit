---
name: typescript-frontend-architecture
description: Design and build Angular components, services, and feature folders in this TypeScript frontend the way a senior engineer would - standalone components, signals, typed inputs, clear ownership. Use when creating or refactoring a component, service, route, or feature folder.
---

# Frontend architecture

Framework: angular. Before writing, find the closest existing feature and mirror its folder layout, naming, and the primitives it uses (design-system components, services, API client). Never introduce a second way of doing something the codebase already does.

## Structure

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

## Done when

- The change reuses existing primitives, adds no cross-feature imports, and has tests for its behavior.
- Typecheck and lint pass:
```sh
npx --no-install ngc -p tsconfig.app.json --noEmit
npm run lint
```
