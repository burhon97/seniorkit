---
name: php-wordpress
description: Write secure, well-behaved WordPress plugin or theme code - capabilities, nonces, sanitizing and escaping, $wpdb, hooks, and the REST API. Use when adding an admin page, AJAX or REST handler, shortcode, block, option, custom table, or hook.
---

# WordPress

Follow the WordPress Coding Standards and the plugin's existing structure. Every handler is reachable by anyone who can send a request: logged out, a subscriber, or another site.

## Every request handler (admin-post, AJAX, REST, form)

1. **Capability:** `current_user_can('edit_posts')` (or the specific capability), never `is_admin()`, which only means "an admin screen".
2. **Nonce:** `check_admin_referer('my_plugin_save')`, `check_ajax_referer('my_plugin_ajax')`, or the REST `X-WP-Nonce`; a nonce proves intent, not permission, so check both.
3. **Sanitize input:** `sanitize_text_field()`, `sanitize_email()`, `absint()`, `sanitize_key()`, `wp_unslash()` first; validate against allowed values.
4. **Escape output** late: `esc_html()`, `esc_attr()`, `esc_url()`, `wp_kses_post()`; `wp_send_json_success()` for AJAX.
5. **REST routes** declare `args` with `validate_callback`/`sanitize_callback` and a `permission_callback` that checks capabilities; `__return_true` only for public, read-only data.
6. **Redirects:** `wp_safe_redirect()` then `exit`.

## Data

- `$wpdb->prepare()` for every query with a value (`%d`, `%s`, `%f`, `%i`); table names from `$wpdb->prefix`.
- Prefer core APIs: options (`get_option`, autoload off for large values), post meta, custom post types, transients for caches.
- Custom tables via `dbDelta()` in the activation hook with a schema version option.

## Structure

- Prefix or namespace everything (functions, classes, options, hooks, handles); guard direct access with `defined('ABSPATH') || exit;` at the top of each PHP file.
- Do work in hooks (`init`, `admin_menu`, `rest_api_init`), never at file load; enqueue assets with `wp_enqueue_script/style` on the screens that need them.
- Uploads go through `wp_handle_upload()` with allowed MIME types; never move files yourself.
- Strings are translatable (`__()`, `esc_html__()`) with the plugin's text domain.
- Clean up in `uninstall.php`: options, tables, cron events.

## Review checklist

For each new handler answer: which capability, which nonce, which input is sanitized how, which output is escaped how. Search for `$_POST`, `$_GET`, `$_REQUEST`, `echo $`, `->query(`, `__return_true`, and `is_admin()`.
