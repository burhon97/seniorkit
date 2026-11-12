---
name: typescript-frontend-performance
description: Keep this TypeScript frontend fast - bundle size, rendering cost, images, and Core Web Vitals - and measure before and after optimizing. Use when a page is slow, a bundle grows, a list is large, or before shipping a heavy feature.
---

# Frontend performance

Measure first: record the metric you are fixing (bundle size, render count in the React Profiler, LCP/INP/CLS in Lighthouse) before you change anything, and again after. An optimization without a measurement is a guess.

## Loading

1. **Ship less JavaScript.**{{if has "framework" "next"}} Keep components on the server unless they need interactivity; every `"use client"` boundary adds to the bundle.{{end}} Import only what you use (`import debounce from "lodash/debounce"`, never the whole library); check new dependencies' size before adding them.
2. **Split by route and by interaction.** Lazy-load heavy, below-the-fold, or rarely used UI ({{if has "framework" "next"}}`next/dynamic`{{else}}`React.lazy` + `Suspense`{{end}}): editors, charts, modals.
3. **Images and fonts.** {{if has "framework" "next"}}Use `next/image` with explicit `width`/`height` (or `fill` + `sizes`) and `next/font`.{{else}}Serve sized, modern-format images with `width`/`height` set and `loading="lazy"` below the fold; self-host fonts with `font-display: swap`.{{end}} Mark the LCP image as priority.
4. **No layout shift.** Reserve space for images, ads, and async content.

## Rendering

1. **Find the cause.** Use the React Profiler to see which components re-render and why before memoizing.
2. **Fix structure before memoizing.** Move state down to the component that uses it; lift expensive children out as `children`; split contexts so a change does not re-render every consumer.
3. **Memoize deliberately.** `useMemo` for expensive derivations, `useCallback`/`memo` only when a prop identity actually triggers costly re-renders.
4. **Large lists.** Paginate or virtualize lists beyond a few hundred rows.
5. **Keep interactions responsive.** Debounce input-driven work; use `useTransition`/`useDeferredValue` for non-urgent updates; move heavy computation off the main thread.

## Data

Avoid request waterfalls and duplicate fetches (see `typescript-frontend-data`); cache responses and prefetch the likely next view.

## Done when

The measured metric improved, nothing regressed, and the build still passes:
```sh
{{if has "script" "build"}}{{run "build"}}{{else}}npm run build{{end}}
```
