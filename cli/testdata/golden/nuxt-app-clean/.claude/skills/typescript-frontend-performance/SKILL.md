---
name: typescript-frontend-performance
description: Keep this TypeScript frontend fast - bundle size, rendering cost, images, and Core Web Vitals - and measure before and after optimizing. Use when a page is slow, a bundle grows, a list is large, or before shipping a heavy feature.
---

# Frontend performance

Measure first: record the metric you are fixing (bundle size, render count in the Vue DevTools performance tab, LCP/INP/CLS in Lighthouse) before you change anything, and again after. An optimization without a measurement is a guess.

## Loading

1. **Ship less JavaScript.** Import only what you use (`import debounce from "lodash-es/debounce"`, never the whole library); check new dependencies' size before adding them.
2. **Split by route and by interaction.** Pages are split automatically; lazy-load heavy, below-the-fold UI with the `Lazy` prefix (`<LazyChart />`): editors, charts, modals.
3. **Images and fonts.** Use `<NuxtImg>` (`@nuxt/image`) with explicit `width`/`height` and `@nuxt/fonts`. Mark the LCP image as priority.
4. **No layout shift.** Reserve space for images, ads, and async content.

## Rendering

1. **Find the cause.** Use Vue DevTools to see which components re-render and why before optimizing.
2. **Fix structure before caching.** Move state down to the component that uses it; split large components so a change re-renders less; derive with `computed()`, which caches, instead of methods in the template.
3. **Reactivity cost.** Hold large, read-only data in `shallowRef` or `markRaw`; use `v-once`/`v-memo` only after measuring.
4. **Large lists.** `v-for` with stable `:key`s; paginate or virtualize lists beyond a few hundred rows.
5. **Keep interactions responsive.** Debounce input-driven work; move heavy computation off the main thread.

## Data

Avoid request waterfalls and duplicate fetches (see `typescript-frontend-data`); cache responses and prefetch the likely next view.

## Done when

The measured metric improved, nothing regressed, and the build still passes:
```sh
pnpm build
```
