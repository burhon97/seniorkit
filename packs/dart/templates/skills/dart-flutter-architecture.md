---
name: dart-flutter-architecture
description: Design and build screens, widgets, and state in this Flutter app the way a senior engineer would - small const widgets, {{if has "state" "riverpod"}}Riverpod{{else if has "state" "bloc"}}BLoC{{else}}a clear state layer{{end}}, repositories, and feature folders. Use when creating or refactoring a screen, widget, provider or bloc, route, or feature.
---

# App architecture

Platforms: {{facet "platform"}}{{if has "state" "riverpod"}}; state with Riverpod{{else if has "state" "bloc"}}; state with BLoC{{else if has "state" "provider"}}; state with Provider{{end}}{{if has "navigation" "go_router"}}; routing with go_router{{else if has "navigation" "auto_route"}}; routing with auto_route{{end}}. Before writing, find the closest existing feature and mirror its folders, naming, and widgets.

## Layers

- **UI:** widgets render a state object and call methods on the state layer; no HTTP, storage, or business rules in widgets.
- **State:** {{if has "state" "riverpod"}}`Notifier`/`AsyncNotifier` providers (annotated with `@riverpod` if the project uses riverpod_generator) that expose immutable state; widgets `ref.watch` them and call `ref.read(provider.notifier)` for actions.{{else if has "state" "bloc"}}a `Cubit` or `Bloc` per screen with immutable states (sealed classes or `copyWith`); widgets use `BlocBuilder`/`BlocListener` and add events.{{else}}a controller or view model (`ChangeNotifier` or `ValueNotifier`) per screen with immutable state.{{end}}
- **Data:** repositories own each kind of data and combine the API client and local storage; the state layer talks only to repositories.
- **Feature folders** under `lib/` (`lib/notes/{data,state,ui}`); shared widgets and theme in a common folder.

## Widgets

1. **Small widget classes,** not helper methods returning widgets, with `const` constructors and `final` fields.
2. **No side effects in `build`:** start loading in the notifier or bloc, in `initState`, or through the state layer; never call an API from `build`.
3. **State shape:** one immutable state per screen with loading, empty, error, and data, modeled with a `sealed` class or `AsyncValue`, and an exhaustive `switch`.
4. **Context after await:** check `if (!context.mounted) return;` before using `BuildContext` after any `await`.
5. **Dispose** `TextEditingController`, `AnimationController`, `ScrollController`, stream subscriptions, and timers.
6. **Theme and layout:** colors and text styles from `Theme.of(context)`, never hardcoded; layouts adapt to screen size (`LayoutBuilder`, `MediaQuery.sizeOf`){{if has "platform" "web"}} and to web and desktop widths{{end}}.
{{- if has "navigation" "go_router"}}
7. **Navigation** with typed go_router routes and redirects for auth; deep links map to routes, never to raw widget pushes.
{{- end}}

## Done when

The screen handles loading, empty, error, and data, survives rotation and backgrounding, and has unit tests for its state and a widget test. Then run:
```sh
flutter analyze && flutter test
```
