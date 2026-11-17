---
name: typescript-frontend-performance
description: Keep this TypeScript frontend fast - bundle size, rendering cost, images, and Core Web Vitals - and measure before and after optimizing. Use when a page is slow, a bundle grows, a list is large, or before shipping a heavy feature.
---

# Frontend performance

Measure first: record the metric you are fixing (bundle size, render count in the Angular DevTools profiler, LCP/INP/CLS in Lighthouse) before you change anything, and again after. An optimization without a measurement is a guess.

## Loading

1. **Ship less JavaScript.** Keep the `angular.json` bundle budgets and fix what breaks them instead of raising them. Import only what you use; check new dependencies' size before adding them.
2. **Split by route and by interaction.** Lazy-load every feature route (`loadComponent`/`loadChildren`) and heavy, below-the-fold UI with `@defer (on viewport)`: editors, charts, modals.
3. **Images and fonts.** Use `NgOptimizedImage` (`ngSrc`) with `width`/`height` and mark the LCP image `priority`; self-host fonts with `font-display: swap`.
4. **No layout shift.** Reserve space for images, ads, and async content.

## Rendering

1. **Find the cause.** Use the Angular DevTools profiler to see which components run change detection and why before optimizing.
2. **OnPush and signals.** Components use `OnPush` and read state from signals, so only the views whose signals changed update.
3. **Cheap templates.** No method calls or new objects in bindings; derive with `computed()` or pure pipes.
4. **Large lists.** `@for` with a stable `track` id; paginate or virtualize (CDK `cdk-virtual-scroll-viewport`) beyond a few hundred rows.
5. **Keep interactions responsive.** Debounce input-driven work (`debounceTime`); move heavy computation to a Web Worker.

## Data

Avoid request waterfalls and duplicate fetches (see `typescript-frontend-data`); cache responses and prefetch the likely next view.

## Done when

The measured metric improved, nothing regressed, and the build still passes:
```sh
npm run build
```
