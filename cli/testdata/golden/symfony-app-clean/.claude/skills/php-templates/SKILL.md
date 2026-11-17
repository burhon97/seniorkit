---
name: php-templates
description: Build and review server-rendered views in this PHP project (Twig) - escaping, forms with CSRF tokens, components, and accessibility. Use when creating or changing a view, layout, component, form, or email template.
---

# Views and templates

Twig in `templates/`. Reuse the existing layouts, components, and partials before adding new ones.

## Escaping

1. **Escape by default.** Keep autoescape on; `|raw` is only for HTML you built or sanitized (`|sanitize_html`).
2. **Context matters.** Attributes are quoted (`href="..."`); URLs from users are checked for `http(s):`; values passed to JavaScript go through `|json_encode|e('html_attr')`, never string concatenation.
3. **No logic in views.** Views get prepared data; no queries, no `$_GET`, and no business rules in templates.

## Forms

- Every state-changing form posts with a CSRF token: `{{ csrf_token('form_id') }}` or Symfony Forms (which add it).
- Show the server's validation errors next to each field, keep the user's input (the submitted value), and link errors to inputs with `aria-describedby`.
- Never rely on hidden fields or disabled inputs for security; the server checks everything again.

## Components and accessibility

- Extract repeated markup into Twig components or `{% include %}` with `only` with explicit inputs.
- Semantic HTML first: `<button>` for actions, `<a href>` for navigation, `<label for>` on every input, one `<h1>`, `alt` on images, and `lang` on `<html>`.
- Never remove focus outlines; keep contrast at 4.5:1.

## Review checklist

Search the diff for `|raw`, `autoescape false`, inline `<script>` with interpolated data, and forms without a CSRF token. Each hit needs a fix or a reason.
