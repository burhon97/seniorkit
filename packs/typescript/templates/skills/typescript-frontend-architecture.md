---
name: typescript-frontend-architecture
description: Design and build React components, hooks, and feature modules in this TypeScript frontend the way a senior engineer would - composition over configuration, clear ownership, typed props. Use when creating or refactoring a component, hook, page, or feature folder.
---

# Frontend architecture

Framework: {{facet "framework"}}. Before writing, find the closest existing feature and mirror its folder layout, naming, and the primitives it uses (design-system components, hooks, API client). Never introduce a second way of doing something the codebase already does.

## Structure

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

## Done when

- The change reuses existing primitives, adds no cross-feature imports, and has tests for its behavior.
- Typecheck and lint pass:
```sh
{{if has "script" "typecheck"}}{{run "typecheck"}}{{else}}npx --no-install tsc --noEmit{{end}}
{{if has "script" "lint"}}{{run "lint"}}{{end}}
```
