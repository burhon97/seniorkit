---
name: php-qa
description: QA-test this PHP application as a running service - start it, then exercise every route over HTTP for success, validation, auth, errors, limits, and concurrency. Use when QA-testing an API, a page, or the whole application before a release.
---

# QA

Framework: {{facet "framework"}}.

## Start the app

```sh
{{if has "framework" "laravel"}}php artisan serve --port=8000{{else if has "framework" "symfony"}}symfony server:start --no-tls --port=8000 || php -S 127.0.0.1:8000 -t public{{else if has "framework" "wordpress"}}npx --no-install wp-env start{{else}}php -S 127.0.0.1:8000 -t public{{end}}
```

Run it in the background, wait until it answers (`curl -s -o /dev/null -w "%{http_code}" "$BASE/"`), and stop it when you are done. If the port is taken (`lsof -i :8000`), use a free one; never stop a process you did not start. Set `BASE` to its URL{{if has "framework" "wordpress"}} (wp-env serves `http://localhost:8888`){{end}}. Use a local or test database only{{if has "framework" "laravel"}}; run `php artisan migrate --seed` first{{else if has "orm" "doctrine"}}; run `bin/console doctrine:migrations:migrate -n` first{{end}}.

## Route matrix

List the routes ({{if has "framework" "laravel"}}`php artisan route:list`{{else if has "framework" "symfony"}}`bin/console debug:router`{{else if has "framework" "wordpress"}}`curl "$BASE/wp-json/"` for REST, and the plugin's `add_action('wp_ajax_...')` hooks{{else}}from the router{{end}}), then call each with `curl -s -i`:

| Case | Expect |
| --- | --- |
| Valid request | 2xx with exactly the documented fields |
| Missing, wrong-type, too-long, unknown fields | 422 or 400 with field errors, nothing saved |
| Malformed JSON, wrong `Content-Type` | 400 or 415, not 500 |
| No credentials, expired or tampered token or session | 401 (or a redirect to login for pages) |
| Another user's record | 403 or 404, never the data |
| A form post without the CSRF token | 419 or 403 |
| Unknown id, unknown route, wrong method | 404 or 405 |
| Oversized body or upload | 413 or 422; the server stays up |
| Same create twice, or 10 in parallel (`seq 10 \| xargs -P10 -I{} curl ...`) | No duplicates or corrupted data |
| Database down | 5xx with a generic page or message, no stack trace |

## Also check

- Error responses and pages never show stack traces, SQL, file paths, or framework versions{{if has "framework" "laravel"}} (no Ignition page){{end}}.
- Output with `<script>`, quotes, and emoji in every text field renders escaped.
- Security headers are present; cookies are `Secure`, `HttpOnly`, and `SameSite`.
- Pages and endpoints answer in under a second for normal data; note slow ones.

## Evidence

For each bug, record the exact `curl` command, the status code, the response body, and the relevant log lines{{if has "framework" "laravel"}} (`storage/logs/laravel.log`){{else if has "framework" "symfony"}} (`var/log/`){{end}}.
