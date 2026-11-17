---
name: typescript-frontend-accessibility
description: Build and review accessible UI in this TypeScript frontend - semantic HTML, keyboard support, focus management, labels, and contrast (WCAG 2.2 AA). Use when building or changing any interactive component, form, dialog, or navigation.
---

# Accessibility

Target WCAG 2.2 AA. Accessibility is a correctness requirement, not polish: a control a keyboard or screen-reader user cannot operate is a bug.

## Rules

1. **Native first.** Use `<button>` for actions, `<a href>` for navigation, `<label>` + input for fields, `<ul>`/`<table>` for lists and data. Never put {{if has "framework" "angular"}}`(click)`{{else if has "framework" "svelte"}}`onclick`{{else if has "framework" "vue"}}`@click`{{else}}`onClick`{{end}} on a `div` or `span`.
2. **Every control has an accessible name:** visible label, `aria-label` for icon-only buttons, `alt` on informative images (`alt=""` on decorative ones).
3. **Keyboard.** Everything clickable is reachable with Tab and operable with Enter/Space; no keyboard traps; visible focus styles are never removed (`outline: none` without a replacement is a bug).
4. **Focus management.** Dialogs move focus inside on open, trap it, close on Escape, and return focus to the trigger. After route changes or deleting an item, put focus somewhere sensible.
5. **Forms.** Associate errors with fields (`aria-invalid`, `aria-describedby`), announce submit results in a live region, and never rely on placeholder text as a label.
6. **Structure.** One `<h1>` per page and headings in order; landmarks (`<main>`, `<nav>`, `<header>`); `lang` on `<html>`.
7. **Color and motion.** Text contrast at least 4.5:1 (3:1 for large text and UI parts); never convey state by color alone; respect `prefers-reduced-motion`.
{{- if has "framework" "svelte"}}
8. **Compiler warnings.** Fix every `a11y_*` warning Svelte reports; never silence one with `svelte-ignore` without a comment explaining why.
9. **ARIA last.**{{else}}
8. **ARIA last.**{{end}} Add ARIA only when no native element fits, and then implement the full keyboard pattern from the ARIA Authoring Practices.

## Test

- Query by role and name in component tests (`getByRole("button", { name: "Save" })`); if you cannot, the component is not accessible.
- Tab through the feature manually: order, visibility, Escape, Enter.
{{- if has "test" "playwright"}}
- Run `@axe-core/playwright` on the page in an end-to-end test and fail on violations.
{{- end}}
