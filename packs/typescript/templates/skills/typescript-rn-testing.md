---
name: typescript-rn-testing
description: Write tests for this React Native app - Jest for logic and hooks, React Native Testing Library for screens{{if has "test" "detox"}}, Detox for end-to-end flows{{else if has "test" "maestro"}}, Maestro for end-to-end flows{{end}} - with native modules mocked once. Use when writing or fixing tests for a screen, hook, API call, storage, or navigation.
---

# Testing

## What to test where

| Layer | Tool |
|---|---|
| Pure logic, API client, storage, migrations | Jest |
| Hooks | `renderHook` from React Native Testing Library |
| Screens and components | React Native Testing Library |
| Critical flows on a device | {{if has "test" "detox"}}Detox{{else if has "test" "maestro"}}Maestro (`.maestro/`){{else}}Maestro or Detox (ask before adding one){{end}} |

## Rules

1. **Query like a user:** `getByRole`, `getByLabelText`, `getByText`; `testID` only when nothing else identifies the element. Interact with `userEvent` (or `fireEvent`) and assert on what is shown.
2. **Every state:** loading, empty, error, and data, plus the rejection path of every validated input and auth check.
3. **Mock at the boundary:** the network (MSW or the API client) and native modules{{if has "framework" "expo"}} (jest-expo already mocks most Expo modules){{end}}, once in the Jest setup file; never mock the component under test.
4. **Navigation:** render the screen inside its navigator{{if has "navigation" "expo-router"}} (`renderRouter` from expo-router/testing-library){{end}} when the test depends on params or navigation.
5. **Async:** `await findBy...` or `waitFor`, never fixed sleeps; use fake timers only for time-based logic and restore them.
6. **Independent tests:** no shared mutable state; reset storage and mocks between tests.
7. **No whole-screen snapshots;** they break on every change and catch little.

## Prove it

Break the code under test (invert a condition, remove a handler) and confirm a test fails, then restore it. Run:
```sh
{{if has "script" "test"}}{{run "test"}}{{else}}npx jest{{end}}
```
