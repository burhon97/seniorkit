---
name: typescript-rn-testing
description: Write tests for this React Native app - Jest for logic and hooks, React Native Testing Library for screens - with native modules mocked once. Use when writing or fixing tests for a screen, hook, API call, storage, or navigation.
---

# Testing

## What to test where

| Layer | Tool |
|---|---|
| Pure logic, API client, storage, migrations | Jest |
| Hooks | `renderHook` from React Native Testing Library |
| Screens and components | React Native Testing Library |
| Critical flows on a device | Maestro or Detox (ask before adding one) |

## Rules

1. **Query like a user:** `getByRole`, `getByLabelText`, `getByText`; `testID` only when nothing else identifies the element. Interact with `userEvent` (or `fireEvent`) and assert on what is shown.
2. **Every state:** loading, empty, error, and data, plus the rejection path of every validated input and auth check.
3. **Mock at the boundary:** the network (MSW or the API client) and native modules (jest-expo already mocks most Expo modules), once in the Jest setup file; never mock the component under test.
4. **Navigation:** render the screen inside its navigator (`renderRouter` from expo-router/testing-library) when the test depends on params or navigation.
5. **Async:** `await findBy...` or `waitFor`, never fixed sleeps; use fake timers only for time-based logic and restore them.
6. **Independent tests:** no shared mutable state; reset storage and mocks between tests.
7. **No whole-screen snapshots;** they break on every change and catch little.

## Prove it

Break the code under test (invert a condition, remove a handler) and confirm a test fails, then restore it. Run:
```sh
npm test
```
