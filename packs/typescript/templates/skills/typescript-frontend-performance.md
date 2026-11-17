---
name: typescript-frontend-performance
description: Keep this TypeScript frontend fast - bundle size, rendering cost, images, and Core Web Vitals - and measure before and after optimizing. Use when a page is slow, a bundle grows, a list is large, or before shipping a heavy feature.
---

# Frontend performance

Measure first: record the metric you are fixing (bundle size, render count in the {{if has "framework" "angular"}}Angular DevTools profiler{{else if has "framework" "svelte"}}browser Performance panel{{else if has "framework" "vue"}}Vue DevTools performance tab{{else}}React Profiler{{end}}, LCP/INP/CLS in Lighthouse) before you change anything, and again after. An optimization without a measurement is a guess.

## Loading

{{- if has "framework" "angular"}}

1. **Ship less JavaScript.** Keep the `angular.json` bundle budgets and fix what breaks them instead of raising them. Import only what you use; check new dependencies' size before adding them.
2. **Split by route and by interaction.** Lazy-load every feature route (`loadComponent`/`loadChildren`) and heavy, below-the-fold UI with `@defer (on viewport)`: editors, charts, modals.
3. **Images and fonts.** Use `NgOptimizedImage` (`ngSrc`) with `width`/`height` and mark the LCP image `priority`; self-host fonts with `font-display: swap`.
{{- else if has "framework" "svelte"}}

1. **Ship less JavaScript.** Import only what you use; check new dependencies' size before adding them, since Svelte's own runtime is small and libraries dominate the bundle.
2. **Split by route and by interaction.** {{if has "framework" "sveltekit"}}Routes are split automatically; {{end}}lazy-load heavy, below-the-fold UI with a dynamic `import()` (`{#await import('./Chart.svelte') then { default: Chart }}`): editors, charts, modals.
3. **Images and fonts.** {{if has "framework" "sveltekit"}}Use `@sveltejs/enhanced-img` (`<enhanced:img>`) for sized, modern-format images{{else}}Serve sized, modern-format images with `width`/`height` set and `loading="lazy"` below the fold{{end}}; self-host fonts with `font-display: swap`. Mark the LCP image as priority.
{{- else if has "framework" "vue"}}

1. **Ship less JavaScript.** Import only what you use (`import debounce from "lodash-es/debounce"`, never the whole library); check new dependencies' size before adding them.
2. **Split by route and by interaction.** {{if has "framework" "nuxt"}}Pages are split automatically; lazy-load heavy, below-the-fold UI with the `Lazy` prefix (`<LazyChart />`){{else}}Lazy-load routes (`component: () => import(...)`) and heavy, below-the-fold UI with `defineAsyncComponent`{{end}}: editors, charts, modals.
3. **Images and fonts.** {{if has "framework" "nuxt"}}Use `<NuxtImg>` (`@nuxt/image`) with explicit `width`/`height` and `@nuxt/fonts`{{else}}Serve sized, modern-format images with `width`/`height` set and `loading="lazy"` below the fold; self-host fonts with `font-display: swap`{{end}}. Mark the LCP image as priority.
{{- else}}

1. **Ship less JavaScript.**{{if has "framework" "next"}} Keep components on the server unless they need interactivity; every `"use client"` boundary adds to the bundle.{{end}} Import only what you use (`import debounce from "lodash/debounce"`, never the whole library); check new dependencies' size before adding them.
2. **Split by route and by interaction.** Lazy-load heavy, below-the-fold, or rarely used UI ({{if has "framework" "next"}}`next/dynamic`{{else}}`React.lazy` + `Suspense`{{end}}): editors, charts, modals.
3. **Images and fonts.** {{if has "framework" "next"}}Use `next/image` with explicit `width`/`height` (or `fill` + `sizes`) and `next/font`.{{else}}Serve sized, modern-format images with `width`/`height` set and `loading="lazy"` below the fold; self-host fonts with `font-display: swap`.{{end}} Mark the LCP image as priority.
{{- end}}
4. **No layout shift.** Reserve space for images, ads, and async content.

## Rendering

{{- if has "framework" "angular"}}

1. **Find the cause.** Use the Angular DevTools profiler to see which components run change detection and why before optimizing.
2. **OnPush and signals.** Components use `OnPush` and read state from signals, so only the views whose signals changed update.
3. **Cheap templates.** No method calls or new objects in bindings; derive with `computed()` or pure pipes.
4. **Large lists.** `@for` with a stable `track` id; paginate or virtualize (CDK `cdk-virtual-scroll-viewport`) beyond a few hundred rows.
5. **Keep interactions responsive.** Debounce input-driven work (`debounceTime`); move heavy computation to a Web Worker.
{{- else if has "framework" "svelte"}}

1. **Find the cause.** Record the interaction in the browser Performance panel and find the slow updates before optimizing.
2. **Fine-grained by default.** Svelte updates only what reads changed state; keep state close to where it is read, and derive with `$derived`, never with `$effect` writing to `$state`.
3. **Reactivity cost.** Hold large, read-only data in `$state.raw` and replace it instead of mutating; avoid deep `$state` proxies for big lists.
4. **Large lists.** Key `{#each}` blocks (`(item.id)`); paginate or virtualize lists beyond a few hundred rows.
5. **Keep interactions responsive.** Debounce input-driven work; move heavy computation off the main thread.
{{- else if has "framework" "vue"}}

1. **Find the cause.** Use Vue DevTools to see which components re-render and why before optimizing.
2. **Fix structure before caching.** Move state down to the component that uses it; split large components so a change re-renders less; derive with `computed()`, which caches, instead of methods in the template.
3. **Reactivity cost.** Hold large, read-only data in `shallowRef` or `markRaw`; use `v-once`/`v-memo` only after measuring.
4. **Large lists.** `v-for` with stable `:key`s; paginate or virtualize lists beyond a few hundred rows.
5. **Keep interactions responsive.** Debounce input-driven work; move heavy computation off the main thread.
{{- else}}

1. **Find the cause.** Use the React Profiler to see which components re-render and why before memoizing.
2. **Fix structure before memoizing.** Move state down to the component that uses it; lift expensive children out as `children`; split contexts so a change does not re-render every consumer.
3. **Memoize deliberately.** `useMemo` for expensive derivations, `useCallback`/`memo` only when a prop identity actually triggers costly re-renders.
4. **Large lists.** Paginate or virtualize lists beyond a few hundred rows.
5. **Keep interactions responsive.** Debounce input-driven work; use `useTransition`/`useDeferredValue` for non-urgent updates; move heavy computation off the main thread.
{{- end}}

## Data

Avoid request waterfalls and duplicate fetches (see `typescript-frontend-data`); cache responses and prefetch the likely next view.

## Done when

The measured metric improved, nothing regressed, and the build still passes:
```sh
{{if has "script" "build"}}{{run "build"}}{{else}}npm run build{{end}}
```
