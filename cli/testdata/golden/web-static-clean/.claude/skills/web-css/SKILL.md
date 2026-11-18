---
name: web-css
description: Write and review stylesheets in SCSS - design tokens, layout with flexbox and grid, responsive mobile-first styles, specificity, focus and motion accessibility, and performance. Use when adding or changing styles, or reviewing them.
---

# Stylesheets

Reuse the existing tokens, mixins, and component classes before adding new ones; search for a similar component first.

## Rules

1. **Tokens:** colors, spacing, radii, and type sizes come from custom properties (`var(--space-3)`) or the project's Sass modules, not new literal values.
2. **Units:** `rem` for type and spacing, `%`/`fr`/`min()`/`clamp()` for fluid sizes, `px` only for hairlines.
3. **Layout:** flexbox for one direction, grid for two; `gap` instead of margins between children; no floats or absolute positioning for layout.
4. **Responsive:** mobile first (`@media (min-width: 48rem)`), container queries for components that live in different widths; test at 320px wide and at 200% zoom.
5. **Specificity:** single class selectors (BEM or the project's convention), no IDs or long descendant chains, no `!important` outside utility classes.
6. **Focus and motion:** never remove the focus outline without a `:focus-visible` style; wrap large animations in `@media (prefers-reduced-motion: no-preference)`.
7. **Color:** text contrast at least 4.5:1; support dark mode through tokens (`prefers-color-scheme`) if the project does.
8. **Performance:** animate only `transform` and `opacity`; `font-display: swap` for web fonts; no huge background images without responsive sizes.

## Sass

- `@use 'tokens' as t;` and `@forward` from an `_index.scss`; never `@import` (removed in Dart Sass 3).
- Nest at most three levels; use `&__element` and `&--modifier` for BEM instead of deep descendant selectors.
- Prefer CSS custom properties for anything that changes at runtime (themes); Sass variables for build-time constants.
- `math.div()` instead of `/` for division.
