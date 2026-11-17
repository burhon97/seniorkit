---
name: kotlin-android-testing
description: Write tests for this Kotlin app that start from user-visible behavior - ViewModel and repository unit tests with coroutines-test, Compose UI tests, and fakes instead of mocks. Use when adding or fixing tests for a screen, ViewModel, repository, or database.
---

# App testing

Frameworks: compose-ui-test, junit4. Unit tests live in `src/test` (JVM, fast), UI and device tests in `src/androidTest`; reuse the existing fakes and test rules.

## What to test

1. **ViewModels:** each event produces the right `UiState` sequence; use `runTest`, an injected `StandardTestDispatcher` (or a `MainDispatcherRule` replacing `Dispatchers.Main`), and fake repositories.
2. **Repositories:** offline-first behavior with a fake network data source and an in-memory database (`Room.inMemoryDatabaseBuilder`): cached data first, refresh on success, error state on failure.
3. **Screens:** Compose UI tests (`createComposeRule()` with the stateless screen composable) that render a state, perform clicks and text input, and assert by text, role, and content description.
4. **Critical journeys** (sign-in, create, edit, delete) get an end-to-end instrumented test.
5. **Migrations** with `MigrationTestHelper`, from every released schema version.

## How

- Fakes for your own interfaces (`FakeNotesRepository`); no mocking library for your own types.
- Collect flows in tests with `backgroundScope` or Turbine if the project has it; advance virtual time instead of sleeping.
- Query by what the user sees; `testTag` only when nothing else identifies the node.
- One behavior per test, named in backticks; no shared mutable state between tests.

## Prove it

Break the code (skip an error state, drop a field) and confirm a test fails, then restore it. Run:
```sh
./gradlew testDebugUnitTest
./gradlew connectedDebugAndroidTest  # with an emulator running
```
