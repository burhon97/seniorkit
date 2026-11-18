---
name: swift-apple-testing
description: Write tests for this Apple app that start from user-visible behavior - Swift Testing unit tests for models and view models with fakes, and XCUITest for critical journeys. Use when adding or fixing tests for a screen, model, service, or persistence code.
---

# App testing

Frameworks: swift-testing. Unit tests live in the app's test target or in each package's `Tests/` folder; reuse the existing fakes and helpers.

## What to test

1. **Models and view models:** each user action produces the right state; inject fake services through protocols; test `@MainActor` code with `@MainActor` tests.
2. **Services:** the API client against a stubbed `URLProtocol` (status codes, decoding errors, timeouts); persistence with an in-memory store (`ModelConfiguration(isStoredInMemoryOnly: true)`).
3. **Critical journeys** (sign-in, create, edit, delete, purchase) with XCUITest: launch with arguments that select fake services, find elements by `accessibilityIdentifier` or label, and assert what the user sees.
4. **Packages** test their own logic with `swift test` where they build on macOS.

## How

- `@Test` functions with `#expect` and `#require`; parameterized `@Test(arguments:)` for tables; suites as structs.
- No sleeps or real network: inject clocks and fakes; UI tests wait with `waitForExistence(timeout:)`.
- One behavior per test, named for it; no shared mutable state between tests.

## Prove it

Break the code (skip an error state, drop a field) and confirm a test fails, then restore it. Run:
```sh
xcodebuild test -scheme <App> -destination 'platform=iOS Simulator,name=iPhone 16'
swift test --package-path Packages/<Package>   # local packages that build on macOS
```
