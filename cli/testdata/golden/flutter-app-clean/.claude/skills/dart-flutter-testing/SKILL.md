---
name: dart-flutter-testing
description: Write Flutter tests that start from user-visible behavior - unit tests for notifiers and repositories, widget tests for screens, and integration tests for critical journeys, with fakes instead of real services. Use when adding or fixing tests.
---

# App testing

Frameworks: flutter_test, mocktail. Tests live in `test/` (mirroring `lib/`); reuse the existing fakes and helpers.

## What to test

1. **State:** create a `ProviderContainer` with overrides for repositories (`ProviderContainer(overrides: [notesRepositoryProvider.overrideWithValue(FakeNotesRepository())])`) and assert the states each action produces.
2. **Repositories:** against a fake API (or a mocked HTTP client) and an in-memory database: cached data first, refresh, and each failure type.
3. **Widgets:** `testWidgets` that pump the screen with fake dependencies, interact (`tester.tap`, `tester.enterText`), `pump`, and assert what the user sees (`find.text`, `find.bySemanticsLabel`, `find.byKey`).
4. **Critical journeys** (sign-in, create, edit, delete) as integration tests with `integration_test` on a device or emulator.

## How

- Fakes for your own interfaces; mocktail for third-party boundaries (`when(() => api.fetch()).thenAnswer(...)`).
- Time with `fakeAsync` or `tester.pump(duration)`, never real delays; `pumpAndSettle` only when animations must finish.
- One behavior per test, named for it (`test('shows an error when loading fails', ...)`); `setUp` builds fresh fakes for each test.
- Golden tests only if the project already has them, with fonts loaded.

## Prove it

Break the code (skip an error state, drop a field) and confirm a test fails, then restore it. Run:
```sh
flutter test
```
