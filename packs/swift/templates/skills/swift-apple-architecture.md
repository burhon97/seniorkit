---
name: swift-apple-architecture
description: Design and build screens, models, and feature modules in this {{if has "platform" "ios"}}iOS{{else}}Apple{{end}} app the way a senior engineer would - {{if has "ui" "swiftui"}}SwiftUI with @Observable state{{else}}UIKit with view models{{end}}, the main actor, Swift concurrency, and clear module boundaries. Use when creating or refactoring a screen, view model, navigation flow, or feature package.
---

# App architecture

UI: {{if has "ui" "swiftui"}}SwiftUI{{if has "ui" "uikit"}} with some UIKit{{end}}{{else if has "ui" "uikit"}}UIKit{{else}}AppKit{{end}}{{if has "language" "objc"}}, with Objective-C in older parts{{end}}. Before writing, find the closest existing feature and mirror its folders, packages, and naming.

## Structure

- **Feature modules.** Group code by feature, ideally in local Swift packages (`Packages/Notes`) with a small public API; features depend on core packages, never on each other.
- **Layers:** views render state; an `@MainActor` model or view model owns screen state and calls services; services (networking, persistence) sit behind protocols so tests can fake them.
- **Dependencies** come in through initializers or the environment, never singletons reached from views.
{{- if has "ui" "swiftui"}}

## SwiftUI

1. **State ownership.** `@State` for view-local values and for the `@Observable` model a view owns; pass models down as plain properties or `@Environment`, and bindings for edits. No `@StateObject`/`ObservableObject` in new code.
2. **Small views** with stable identity: `ForEach` over `Identifiable` values, no `AnyView`, no conditional wrapping that resets state.
3. **Async work** in `.task { }` (cancelled with the view) or `.task(id:)`, never `onAppear` with a detached `Task`.
4. **Navigation** with `NavigationStack` and a typed path in the model, so deep links and state restoration work.
5. Use the design system's components, colors, and fonts (semantic `Font.body`, asset colors), never hardcoded sizes or hex colors.
{{- else}}

## UIKit

1. View controllers only bind views to a view model and forward events; layout in code with Auto Layout or in the existing style, no logic in `viewDidLoad`.
2. Lists with diffable data sources (`UICollectionViewDiffableDataSource`) and cell registrations.
3. Observe view model state with `withObservationTracking`, Combine, or async sequences, and stop when the view disappears.
{{- end}}

## Concurrency

- UI-facing models are `@MainActor`; disk, network, and decoding run in `async` functions off the main actor.
- No `DispatchQueue.main.async` or completion handlers in new code; bridge old APIs with `withCheckedThrowingContinuation`.
{{- if has "swift_mode" "v6"}}
- Swift 6 mode: values crossing actors are `Sendable`; fix isolation errors instead of adding `@unchecked Sendable` or `nonisolated(unsafe)`.
{{- end}}

## Done when

The screen handles loading, empty, error, and content; works in light and dark mode, with large text, and in every supported orientation; and its model has unit tests.
