---
name: php-templates
description: Build and review server-rendered views in this PHP project ({{if has "templates" "blade"}}Blade{{else if has "templates" "twig"}}Twig{{else}}WordPress templates{{end}}) - escaping, forms with CSRF tokens, components, and accessibility. Use when creating or changing a view, layout, component, form, or email template.
---

# Views and templates

{{if has "templates" "blade"}}Blade in `resources/views/`{{else if has "templates" "twig"}}Twig in `templates/`{{else}}WordPress theme and plugin templates{{end}}. Reuse the existing layouts, components, and partials before adding new ones.

## Escaping

1. **Escape by default.** {{if has "templates" "blade"}}`{{"{{ $value }}"}}` escapes; `{!! $html !!}` does not and is only for HTML you built or sanitized (HTMLPurifier).{{else if has "templates" "twig"}}Keep autoescape on; `|raw` is only for HTML you built or sanitized (`|sanitize_html`).{{else}}Escape late, right where you print: `esc_html()`, `esc_attr()`, `esc_url()`, `esc_js()`, and `wp_kses_post()` for allowed HTML.{{end}}
2. **Context matters.** Attributes are quoted (`href="..."`); URLs from users are checked for `http(s):`; values passed to JavaScript go through {{if has "templates" "blade"}}`@json($data)` or `Js::from()`{{else if has "templates" "twig"}}`|json_encode|e('html_attr')`{{else}}`wp_json_encode()` and `esc_attr()`{{end}}, never string concatenation.
3. **No logic in views.** Views get prepared data; no queries, no `$_GET`, and no business rules in templates.

## Forms

- Every state-changing form posts with a CSRF token: {{if has "templates" "blade"}}`@csrf`, plus `@method('PUT')` or `@method('DELETE')`{{else if has "templates" "twig"}}`{{"{{ csrf_token('form_id') }}"}}` or Symfony Forms (which add it){{else}}`wp_nonce_field('action_name')`, checked with `check_admin_referer()`{{end}}.
- Show the server's validation errors next to each field{{if has "templates" "blade"}} (`@error('email')`){{end}}, keep the user's input ({{if has "templates" "blade"}}`old('email')`{{else}}the submitted value{{end}}), and link errors to inputs with `aria-describedby`.
- Never rely on hidden fields or disabled inputs for security; the server checks everything again.

## Components and accessibility

- Extract repeated markup into {{if has "templates" "blade"}}Blade components (`<x-button>`){{else if has "templates" "twig"}}Twig components or `{% include %}` with `only`{{else}}template parts (`get_template_part()`){{end}} with explicit inputs.
- Semantic HTML first: `<button>` for actions, `<a href>` for navigation, `<label for>` on every input, one `<h1>`, `alt` on images, and `lang` on `<html>`.
- Never remove focus outlines; keep contrast at 4.5:1.

## Review checklist

Search the diff for {{if has "templates" "blade"}}`{!!`, `@php`{{else if has "templates" "twig"}}`|raw`, `autoescape false`{{else}}`echo $`, `print $`, `_e(` without escaping{{end}}, inline `<script>` with interpolated data, and forms without a CSRF token. Each hit needs a fix or a reason.
