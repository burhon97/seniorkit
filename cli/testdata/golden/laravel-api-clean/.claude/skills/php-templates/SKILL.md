---
name: php-templates
description: Build and review server-rendered views in this PHP project (Blade) - escaping, forms with CSRF tokens, components, and accessibility. Use when creating or changing a view, layout, component, form, or email template.
---

# Views and templates

Blade in `resources/views/`. Reuse the existing layouts, components, and partials before adding new ones.

## Escaping

1. **Escape by default.** `{{ $value }}` escapes; `{!! $html !!}` does not and is only for HTML you built or sanitized (HTMLPurifier).
2. **Context matters.** Attributes are quoted (`href="..."`); URLs from users are checked for `http(s):`; values passed to JavaScript go through `@json($data)` or `Js::from()`, never string concatenation.
3. **No logic in views.** Views get prepared data; no queries, no `$_GET`, and no business rules in templates.

## Forms

- Every state-changing form posts with a CSRF token: `@csrf`, plus `@method('PUT')` or `@method('DELETE')`.
- Show the server's validation errors next to each field (`@error('email')`), keep the user's input (`old('email')`), and link errors to inputs with `aria-describedby`.
- Never rely on hidden fields or disabled inputs for security; the server checks everything again.

## Components and accessibility

- Extract repeated markup into Blade components (`<x-button>`) with explicit inputs.
- Semantic HTML first: `<button>` for actions, `<a href>` for navigation, `<label for>` on every input, one `<h1>`, `alt` on images, and `lang` on `<html>`.
- Never remove focus outlines; keep contrast at 4.5:1.

## Review checklist

Search the diff for `{!!`, `@php`, inline `<script>` with interpolated data, and forms without a CSRF token. Each hit needs a fix or a reason.
