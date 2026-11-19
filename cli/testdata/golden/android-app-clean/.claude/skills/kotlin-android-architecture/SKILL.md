---
name: kotlin-android-architecture
description: Design and build screens, ViewModels, and feature modules in this Kotlin Android app the way a senior engineer would - unidirectional data flow, Compose, lifecycle-aware state, and clear module boundaries. Use when creating or refactoring a screen, ViewModel, navigation route, or feature module.
---

# App architecture

UI: Jetpack Compose, DI with Hilt. Before writing, find the closest existing feature and mirror its modules, packages, and naming.

## Layers

- **UI layer:** composables render a single `UiState` and send events; a `ViewModel` holds the state as `StateFlow<UiState>` and calls use cases or repositories.
- **Data layer:** repositories are the single source of truth for each kind of data; they combine local storage and network and expose `Flow`s; data sources are internal to them.
- **Domain layer** (optional): use cases only when logic is shared by several ViewModels.
- **Modules:** `:feature:*` depend on `:core:*`, never on each other; features expose a navigation entry and nothing else.

## State and events

1. **One immutable `UiState`** per screen (`data class` or `sealed interface` with Loading, Content, Error); derive values in the ViewModel, not the UI.
2. **Expose** `StateFlow` built with `stateIn(viewModelScope, SharingStarted.WhileSubscribed(5_000), initial)`; never expose `MutableStateFlow`.
3. **Collect lifecycle-aware:** `collectAsStateWithLifecycle()`; never collect in `onCreate` without a lifecycle bound.
4. **Events up, state down:** user actions call ViewModel functions; one-off effects (navigation, snackbars) become state the UI consumes and clears.
5. **Survive process death:** keep navigation arguments and user input in `SavedStateHandle`; never hold a `Context`, `View`, or `Activity` in a ViewModel.

## Compose

- Screen composables take state and lambdas (`NotesScreen(state, onAddClick)`), with a thin route composable that gets the ViewModel; previews use the stateless one.
- Hoist state to the lowest common owner; `remember` only UI-local state; use `rememberSaveable` for input.
- Stable parameters (immutable types, `@Immutable`/`@Stable` where needed), `key`s in `LazyColumn` items, and no work in composition (side effects in `LaunchedEffect`).
- Use the design system components and theme tokens (`MaterialTheme.colorScheme`), never hardcoded colors or dimensions.

## Done when

The screen handles loading, empty, error, and content; rotation and process death keep its state; and ViewModel tests cover each event. Then run:
```sh
./gradlew testDebugUnitTest lintDebug
```
