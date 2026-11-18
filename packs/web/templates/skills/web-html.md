---
name: web-html
description: Write and review HTML pages and server-rendered templates - semantic structure, accessible forms and images, keyboard use, metadata, and safe third-party scripts (SRI, CSP, no inline handlers). Use when adding or changing a page, template, or form, or reviewing one.
---

# HTML pages and templates

Mirror the existing layout templates, partials, and naming. Native elements first: they bring keyboard support and screen-reader meaning for free; ARIA only fills real gaps.

## Page skeleton

```html
<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>Orders - Shop</title>
  <meta name="description" content="Your recent orders and their status.">
  <link rel="stylesheet" href="/css/main.css">
  <script src="/js/main.js" defer></script>
</head>
<body>
  <a class="skip-link" href="#main">Skip to content</a>
  <header>...<nav aria-label="Main">...</nav></header>
  <main id="main">
    <h1>Orders</h1>
    ...
  </main>
  <footer>...</footer>
</body>
</html>
```

## Rules

1. **Structure:** landmarks (`header`, `nav`, `main`, `footer`), one `h1`, headings in order without skipping levels, lists for lists, `table` with `th scope` for tabular data only.
2. **Actions and links:** `<button type="button">` for actions, `<a href>` for navigation; never a clickable `div` or `span`, never `href="#"` for an action.
3. **Forms:** every input has a `<label for>` (placeholders are not labels); group related fields in `fieldset` + `legend`; use the right `type` (`email`, `tel`, `number`) and `autocomplete`; show errors next to the field, linked with `aria-describedby`, and not by color alone.
4. **Images and media:** meaningful `alt`, or `alt=""` for decoration; `width` and `height` to stop layout shift; `loading="lazy"` below the fold; captions for video.
5. **Keyboard:** everything works with Tab, Shift+Tab, Enter, Space, and Escape; focus stays visible; no positive `tabindex`; dialogs trap and restore focus (`<dialog>` does this).
6. **Viewport and zoom:** never `user-scalable=no` or `maximum-scale=1`.
7. **Third-party code:** scripts from a CDN carry `integrity` and `crossorigin="anonymous"`; everything loads over `https://`; no inline `onclick=` or inline scripts, so the Content Security Policy can forbid `unsafe-inline`.
8. **Templates:** let the template engine escape output (`{{"{{"}} value {{"}}"}}`); mark content safe only for HTML you produced and sanitized, never for user input. Every form that changes data has the framework's CSRF token.

## Before you finish

- [ ] Tab through the page: every control reachable, in a sensible order, with visible focus.
- [ ] Validated (W3C validator or the project's HTML linter) and scanned with axe or Lighthouse.
- [ ] Text contrast at least 4.5:1 (3:1 for large text and UI parts).
