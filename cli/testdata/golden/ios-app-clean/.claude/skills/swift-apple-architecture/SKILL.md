---
name: swift-apple-architecture
description: Design and build screens, models, and feature modules in this iOS app the way a senior engineer would - SwiftUI with @Observable state, the main actor, Swift concurrency, and clear module boundaries. Use when creating or refactoring a screen, view model, navigation flow, or feature package.
---

# App architecture

UI: SwiftUI. Before writing, find the closest existing feature and mirror its folders, packages, and naming.

## Structure

- **Feature modules.** Group code by feature, ideally in local Swift packages (`Packages/Notes`) with a small public API; features depend on core packages, never on each other.
- **Layers:** views render state; an `@MainActor` model or view model owns screen state and calls services; services (networking, persistence) sit behind protocols so tests can fake them.
- **Dependencies** come in through initializers or the environment, never singletons reached from views.

## SwiftUI

1. **State ownership.** `@State` for view-local values and for the `@Observable` model a view owns; pass models down as plain properties or `@Environment`, and bindings for edits. No `@StateObject`/`ObservableObject` in new code.
2. **Small views** with stable identity: `ForEach` over `Identifiable` values, no `AnyView`, no conditional wrapping that resets state.
3. **Async work** in `.task { }` (cancelled with the view) or `.task(id:)`, never `onAppear` with a detached `Task`.
4. **Navigation** with `NavigationStack` and a typed path in the model, so deep links and state restoration work.
5. Use the design system's components, colors, and fonts (semantic `Font.body`, asset colors), never hardcoded sizes or hex colors.

## Concurrency

- UI-facing models are `@MainActor`; disk, network, and decoding run in `async` functions off the main actor.
- No `DispatchQueue.main.async` or completion handlers in new code; bridge old APIs with `withCheckedThrowingContinuation`.
- Swift 6 mode: values crossing actors are `Sendable`; fix isolation errors instead of adding `@unchecked Sendable` or `nonisolated(unsafe)`.

## Done when

The screen handles loading, empty, error, and content; works in light and dark mode, with large text, and in every supported orientation; and its model has unit tests.
