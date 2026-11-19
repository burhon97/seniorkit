---
name: swift-apple-performance
description: Keep this Apple app fast and light - launch time, SwiftUI view updates, scrolling, memory, battery, and app size - and measure with Instruments before and after optimizing. Use when a screen is slow or janky, launch regresses, memory grows, or before shipping a heavy feature.
---

# App performance

Measure first, on a release build on a real device, with Instruments (Time Profiler, Hangs, Allocations, Leaks, SwiftUI) or MetricKit data. An optimization without a measurement is a guess.

## Launch

1. Do the minimum before the first frame: no synchronous network, disk scans, or heavy SDK setup in `init` or `application(_:didFinishLaunchingWithOptions:)`.
2. Show cached content first; load the rest in `.task`.

## Rendering

1. **Find the cause** with the SwiftUI instrument (body evaluations and their causes) before changing code.
2. Keep `body` cheap: no formatting, sorting, or filtering in it; precompute in the model.
3. Observe narrowly: views read only the properties they show, so `@Observable` invalidates fewer views; split large views.
4. Lists use `List`/`LazyVStack` with stable ids; images are downsampled to their display size.
5. Keep the main thread free: decoding, image processing, and disk access run in async functions off the main actor.

## Memory and battery

- No retain cycles: `[weak self]` in long-lived closures, cancelled tasks and observations when screens go away; check with the Leaks instrument and the memory graph.
- Cache with `NSCache` (it evicts under pressure), not unbounded dictionaries.
- Batch network calls, use background `URLSession` for large transfers, and stop location and sensor updates when they are not needed.

## Size

Check new packages' binary size, use asset catalogs and SF Symbols, and keep debug-only code out of release builds.

## Done when

The measured metric improved on a release build, nothing regressed, and the tests still pass.
