---
name: kotlin-android-performance
description: Keep this Kotlin app fast and light - startup, {{if has "ui" "compose"}}recomposition{{else}}layout and rendering{{end}}, scrolling, memory, battery, and APK size - and measure before and after optimizing. Use when a screen is slow or janky, startup regresses, memory grows, or before shipping a heavy feature.
---

# App performance

Measure first, on a release build on a real device: startup time (Macrobenchmark or `adb shell am start -W`), frame timing (JankStats or the Profiler), and memory. An optimization without a measurement is a guess.

## Startup

1. Do nothing heavy in `Application.onCreate`; initialize libraries lazily or with App Startup.
2. Keep the first screen's work off the main thread; show content from local storage first.
3. Ship a Baseline Profile for startup and the main journeys, and keep R8 (minify and shrink) on for release builds.

## Rendering
{{- if has "ui" "compose"}}

1. **Find the cause** with the Layout Inspector's recomposition counts before changing code.
2. Pass stable, immutable parameters; read fast-changing state as late as possible (lambdas like `Modifier.offset { }`, `derivedStateOf` for values derived from scroll state).
3. `LazyColumn`/`LazyRow` items have stable `key`s and `contentType`; never put a lazy list inside a scrollable column.
4. No allocation or computation in composition: `remember` expensive values keyed by their inputs.
{{- else}}

1. **Find the cause** with Profile GPU Rendering and the Layout Inspector before changing code.
2. Flat layouts (ConstraintLayout), no nested weights, and `RecyclerView` with `ListAdapter`/`DiffUtil` and stable ids.
3. No work in `onBindViewHolder` or `onDraw` beyond binding; load images with the existing image library, sized to the view.
{{- end}}
{{if has "ui" "compose"}}5{{else}}4{{end}}. Keep the main thread free: no disk, network, or database work on it (StrictMode in debug builds catches it).

## Memory and battery

- No leaks: never keep Activities, Views, or Context in singletons or long-lived objects; check with LeakCanary if the project uses it.
- Images decoded at display size and cached by the image library.
- Batch background work in WorkManager with constraints; no wake locks or polling loops; stop location and sensor updates when the screen stops.

## Size

Check new dependencies' size, keep resources shrinking on, and prefer vector drawables and WebP.

## Done when

The measured metric improved on a release build, nothing regressed, and the build still passes:
```sh
{{jvm "-B verify" "assembleRelease"}}
```
