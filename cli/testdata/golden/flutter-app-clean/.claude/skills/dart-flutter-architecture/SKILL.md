---
name: dart-flutter-architecture
description: Design and build screens, widgets, and state in this Flutter app the way a senior engineer would - small const widgets, Riverpod, repositories, and feature folders. Use when creating or refactoring a screen, widget, provider or bloc, route, or feature.
---

# App architecture

Platforms: android, ios; state with Riverpod; routing with go_router. Before writing, find the closest existing feature and mirror its folders, naming, and widgets.

## Layers

- **UI:** widgets render a state object and call methods on the state layer; no HTTP, storage, or business rules in widgets.
- **State:** `Notifier`/`AsyncNotifier` providers (annotated with `@riverpod` if the project uses riverpod_generator) that expose immutable state; widgets `ref.watch` them and call `ref.read(provider.notifier)` for actions.
- **Data:** repositories own each kind of data and combine the API client and local storage; the state layer talks only to repositories.
- **Feature folders** under `lib/` (`lib/notes/{data,state,ui}`); shared widgets and theme in a common folder.

## Widgets

1. **Small widget classes,** not helper methods returning widgets, with `const` constructors and `final` fields.
2. **No side effects in `build`:** start loading in the notifier or bloc, in `initState`, or through the state layer; never call an API from `build`.
3. **State shape:** one immutable state per screen with loading, empty, error, and data, modeled with a `sealed` class or `AsyncValue`, and an exhaustive `switch`.
4. **Context after await:** check `if (!context.mounted) return;` before using `BuildContext` after any `await`.
5. **Dispose** `TextEditingController`, `AnimationController`, `ScrollController`, stream subscriptions, and timers.
6. **Theme and layout:** colors and text styles from `Theme.of(context)`, never hardcoded; layouts adapt to screen size (`LayoutBuilder`, `MediaQuery.sizeOf`).
7. **Navigation** with typed go_router routes and redirects for auth; deep links map to routes, never to raw widget pushes.

## Done when

The screen handles loading, empty, error, and data, survives rotation and backgrounding, and has unit tests for its state and a widget test. Then run:
```sh
flutter analyze && flutter test
```
