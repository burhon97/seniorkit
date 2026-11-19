---
name: dart-flutter-performance
description: Keep this Flutter app smooth - rebuild cost, list and image performance, jank, startup, memory, and app size - and measure with DevTools in profile mode before and after optimizing. Use when a screen janks, a list stutters, startup regresses, memory grows, or before shipping a heavy feature.
---

# App performance

Measure first, in profile mode on a real device (`flutter run --profile`), with Flutter DevTools (Performance, CPU profiler, Memory, Widget rebuild counts). Debug-mode timings mean nothing.

## Rebuilds

1. **Find what rebuilds** with DevTools' rebuild counts before changing code.
2. `const` widgets and constructors everywhere they apply; split large widgets so state changes rebuild only the part that depends on them.
3. Watch narrowly: {{if has "state" "riverpod"}}`ref.watch(provider.select((s) => s.title))`{{else if has "state" "bloc"}}`BlocSelector` or `buildWhen`{{else}}`ValueListenableBuilder` or `Selector` on the field that changes{{end}}, not the whole state.
4. No work in `build`: sort, filter, and format in the state layer.

## Lists and images

- `ListView.builder`/`SliverList` for long lists, with stable `Key`s for reorderable items; never a `Column` of hundreds of children in a `SingleChildScrollView`.
- Images at display size (`cacheWidth`/`cacheHeight`, or `ResizeImage`), cached, with placeholders; precache the next screen's hero images.

## Jank and startup

- Keep the UI thread free: JSON parsing, encryption, and image processing in an isolate (`compute`, `Isolate.run`).
- Avoid `saveLayer` triggers in scrolling content (`Opacity` over large subtrees, clips); use `FadeTransition`/`AnimatedOpacity`.
- Defer heavy initialization until after the first frame; load what the first screen needs only.

## Memory and size

- Dispose controllers and cancel subscriptions; check DevTools' Memory view for widgets and images that keep growing.
- Check package and asset sizes (`flutter build appbundle --analyze-size`); use deferred imports on the web for large features.

## Done when

The measured metric improved in profile mode, nothing regressed, and `flutter analyze` and `flutter test` pass.
