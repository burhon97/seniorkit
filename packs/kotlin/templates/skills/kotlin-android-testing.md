---
name: kotlin-android-testing
description: Write tests for this Kotlin app that start from user-visible behavior - ViewModel and repository unit tests with coroutines-test, {{if has "ui" "compose"}}Compose UI tests{{else}}Espresso tests{{end}}, and fakes instead of mocks. Use when adding or fixing tests for a screen, ViewModel, repository, or database.
---

# App testing

Frameworks: {{facet "test"}}. Unit tests live in `src/test` (JVM, fast), UI and device tests in `src/androidTest`; reuse the existing fakes and test rules.

## What to test

1. **ViewModels:** each event produces the right `UiState` sequence; use `runTest`, an injected `StandardTestDispatcher` (or a `MainDispatcherRule` replacing `Dispatchers.Main`), and fake repositories.
2. **Repositories:** offline-first behavior with a fake network data source and an in-memory database{{if has "orm" "room"}} (`Room.inMemoryDatabaseBuilder`){{end}}: cached data first, refresh on success, error state on failure.
3. **Screens:** {{if has "ui" "compose"}}Compose UI tests (`createComposeRule()` with the stateless screen composable) that render a state, perform clicks and text input, and assert by text, role, and content description{{else}}Espresso tests that render the screen with fake data and assert by text and content description{{end}}.
4. **Critical journeys** (sign-in, create, edit, delete) get an end-to-end instrumented test.
{{- if has "orm" "room"}}
5. **Migrations** with `MigrationTestHelper`, from every released schema version.
{{- end}}

## How

- Fakes for your own interfaces (`FakeNotesRepository`); {{if has "test" "mockk"}}MockK only for third-party boundaries{{else}}no mocking library for your own types{{end}}.
- Collect flows in tests with `backgroundScope` or Turbine if the project has it; advance virtual time instead of sleeping.
- Query by what the user sees; `testTag` only when nothing else identifies the node.
- One behavior per test, named in backticks; no shared mutable state between tests.
{{- if has "test" "robolectric"}}
- Robolectric runs Android-framework code on the JVM for tests that do not need a device.
{{- end}}

## Prove it

Break the code (skip an error state, drop a field) and confirm a test fails, then restore it. Run:
```sh
{{jvm "-B verify" "testDebugUnitTest"}}
{{jvm "-B verify" "connectedDebugAndroidTest"}}  # with an emulator running
```
