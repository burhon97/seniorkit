---
name: typescript-frontend-testing
description: Write frontend tests in this TypeScript project that start from user-visible behavior - component tests with Testing Library and end-to-end tests for critical flows. Use when adding or fixing tests for components, hooks, pages, or user flows.
---

# Frontend testing

Test runner: {{if has "test" "vitest"}}Vitest{{else if has "test" "jest"}}Jest{{else}}none detected - ask the user to add Vitest with `@testing-library/react` before writing tests; do not substitute another runner{{end}}{{if has "test" "playwright"}}, Playwright for end-to-end{{end}}. Put tests next to existing ones and copy their setup and helpers.

## What to test

1. **Acceptance first.** For each user-visible behavior write one test that does what the user does and asserts what the user sees: render, type, click, expect text/role/state.
2. **Then robustness:** loading, empty, error and retry states; validation messages; disabled-while-pending; permission-based UI.
3. **Hooks with logic** get their own tests (`renderHook`); trivial wrappers do not.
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
{{if has "script" "typecheck"}}{{run "typecheck"}}{{else}}npx --no-install tsc --noEmit{{end}}
```
