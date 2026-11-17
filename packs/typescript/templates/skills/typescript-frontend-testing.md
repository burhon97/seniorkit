---
name: typescript-frontend-testing
description: Write frontend tests in this TypeScript project that start from user-visible behavior - component tests with Testing Library and end-to-end tests for critical flows. Use when adding or fixing tests for components, hooks, pages, or user flows.
---

# Frontend testing

Test runner: {{if has "test" "vitest"}}Vitest{{else if has "test" "jest"}}Jest{{else if has "test" "karma"}}Jasmine on Karma (`ng test`){{else}}none detected - ask the user to add Vitest with `@testing-library/{{if has "framework" "angular"}}angular{{else if has "framework" "svelte"}}svelte{{else if has "framework" "vue"}}vue{{else}}react{{end}}` before writing tests; do not substitute another runner{{end}}{{if has "test" "playwright"}}, Playwright for end-to-end{{end}}. Put tests next to existing ones and copy their setup and helpers.

## What to test

1. **Acceptance first.** For each user-visible behavior write one test that does what the user does and asserts what the user sees: render, type, click, expect text/role/state.
2. **Then robustness:** loading, empty, error and retry states; validation messages; disabled-while-pending; permission-based UI.
3. {{if has "framework" "angular"}}**Services with logic** get their own tests through `TestBed.inject`, with `provideHttpClientTesting()` for HTTP{{else if has "framework" "svelte"}}**State modules with logic** (`.svelte.ts`) get their own tests in `.svelte.test.ts` files, which can use runes{{else if has "framework" "vue"}}**Composables with logic** get their own tests (call them inside a test component or `effectScope`){{else}}**Hooks with logic** get their own tests (`renderHook`){{end}}; trivial wrappers do not.
4. **Critical flows** (sign-in, checkout, create/edit/delete) get an end-to-end test{{if has "test" "playwright"}} in Playwright{{end}}.

## How

- Query by role, label, or text (`getByRole`, `getByLabelText`); use `data-testid` only as a last resort. Never query by class name or component internals.
- Drive interactions with `@testing-library/user-event`, and `await` them.
- Mock the network at the boundary (MSW or the API client), not individual components or hooks. Assert on what the user sees, not on mock call counts alone.
- Use fake timers only for time-based logic, and restore them.
- Each test is independent: no shared mutable state, no order dependence.
- No snapshot tests of whole components; they break on every markup change and catch little.

## Prove it

Break the code under test (invert a condition, remove a handler) and confirm a test fails, then restore it. Run:
```sh
{{if has "script" "test"}}{{run "test"}}{{else}}npx vitest run{{end}}
{{if has "script" "typecheck"}}{{run "typecheck"}}{{else if has "script" "type-check"}}{{run "type-check"}}{{else if and (has "script" "check") (has "typechecker" "svelte-check") (not (has "typechecker" "vue-tsc"))}}{{run "check"}}{{else if and (has "typechecker" "svelte-check") (not (has "typechecker" "vue-tsc"))}}npx --no-install svelte-check{{else}}npx --no-install {{if has "typechecker" "vue-tsc"}}vue-tsc{{if has "tsconfig" "solution"}} -b{{end}}{{else if has "framework" "angular"}}ngc -p tsconfig.app.json{{else}}tsc{{if has "tsconfig" "solution"}} -b{{end}}{{end}} --noEmit{{end}}
```
