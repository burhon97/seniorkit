---
name: typescript-frontend-performance
description: Keep this TypeScript frontend fast - bundle size, rendering cost, images, and Core Web Vitals - and measure before and after optimizing. Use when a page is slow, a bundle grows, a list is large, or before shipping a heavy feature.
---

# Frontend performance

Measure first: record the metric you are fixing (bundle size, render count in the browser Performance panel, LCP/INP/CLS in Lighthouse) before you change anything, and again after. An optimization without a measurement is a guess.

## Loading

1. **Ship less JavaScript.** Import only what you use; check new dependencies' size before adding them, since Svelte's own runtime is small and libraries dominate the bundle.
2. **Split by route and by interaction.** Routes are split automatically; lazy-load heavy, below-the-fold UI with a dynamic `import()` (`{#await import('./Chart.svelte') then { default: Chart }}`): editors, charts, modals.
3. **Images and fonts.** Use `@sveltejs/enhanced-img` (`<enhanced:img>`) for sized, modern-format images; self-host fonts with `font-display: swap`. Mark the LCP image as priority.
4. **No layout shift.** Reserve space for images, ads, and async content.

## Rendering

1. **Find the cause.** Record the interaction in the browser Performance panel and find the slow updates before optimizing.
2. **Fine-grained by default.** Svelte updates only what reads changed state; keep state close to where it is read, and derive with `$derived`, never with `$effect` writing to `$state`.
3. **Reactivity cost.** Hold large, read-only data in `$state.raw` and replace it instead of mutating; avoid deep `$state` proxies for big lists.
4. **Large lists.** Key `{#each}` blocks (`(item.id)`); paginate or virtualize lists beyond a few hundred rows.
5. **Keep interactions responsive.** Debounce input-driven work; move heavy computation off the main thread.

## Data

Avoid request waterfalls and duplicate fetches (see `typescript-frontend-data`); cache responses and prefetch the likely next view.

## Done when

The measured metric improved, nothing regressed, and the build still passes:
```sh
npm run build
```
