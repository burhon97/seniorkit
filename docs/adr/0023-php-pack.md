# ADR-0023: PHP pack

- Status: accepted
- Date: 2026-11-17

## Context

PHP is the largest web backend stack SeniorKit did not cover: Laravel and Symfony applications, and WordPress plugins and themes, which are often not Composer projects at all. A Laravel or Symfony app also ships a `package.json` for its assets, so the TypeScript pack applies to the same directory.

## Decision

- **Detection.** `packs/php` applies to a `composer.json`, or to a WordPress plugin or theme found by its `Plugin Name:` or `Theme Name:` header. Packages are JSON paths in `composer.json` (`require`, `require-dev`); nothing is resolved or run. Facets: `framework` (laravel, symfony, slim, wordpress), `orm` (eloquent, doctrine), `database` (from `.env.example`), `auth` (sanctum, passport, symfony-security), `templates` (blade, twig), `test` (pest, phpunit), `static` (phpstan, psalm), `format` (pint, php-cs-fixer, phpcs), `lockfile`, `entry` (artisan), `composer_script`, and `composer_type` (a library ships without its lockfile).
- **Shared facet names, explicit values.** Facet names are shared across packs, and a Laravel directory holds both packs' values, so every PHP condition names its values (`test in ["phpunit", "pest"]`, never bare `test`).
- **Verify.** The formatter in check mode (`pint --test`, `php-cs-fixer check`, or `phpcs`), PHPStan or Psalm, then the tests: the `test` Composer script, `php artisan test`, or Pest/PHPUnit from `vendor/bin`. Nothing runs that Composer did not install.
- **Dependency audit.** `composer audit --locked --format=json` with a new `composer-audit` format: Composer prints `"advisories": []` when clean and an object keyed by package otherwise; high, critical, and unrated advisories block, low and medium do not (as with npm). It needs the network, like npm audit.
- **Checks (30), tuned on real projects** (BookStack, Koel, Monica, the Symfony demo, Contact Form 7, Classic Editor, WordPress Importer), with every false positive fixed: table names interpolated in migrations and `{$wpdb->posts}` are not SQL injection; `assert($x !== false)` is not eval; `ThemeProperties::unserialize(` and method declarations are not `unserialize()`; `{!! $x->render() !!}` and `'key'|trans|raw` are the app's own HTML; Blade `@if(` and docblock `@param (` are not the `@` operator; commented-out `dump()` is not debug output; `env()` in a custom config folder (BookStack's `app/Config/`) is fine. The remaining findings were real: TLS verification off (Monica), an upload moved under its client file name (Koel), raw HTML output of page bodies (BookStack), and AJAX handlers without nonce or capability checks (Contact Form 7).
- **Core learns PHP data:** `**/*.php` joins the cross-stack source files; `FooTest.php` counts as a test; `env('X')` and `$_ENV[` count as environment reads; `seniorkit run` allows `php`, `composer`, and the `vendor/bin` tools; `doctor` can install PHP and Composer; the PHP framework names join the stack labels.

Testing on the starters (`composer create-project laravel/laravel`, `symfony/skeleton` + webapp) changed the core in three places:

- **Nested `.gitignore` files.** The scanner read only the root `.gitignore`; Laravel ignores its generated caches with `bootstrap/cache/.gitignore` (`*`, `!.gitignore`), and they were reported as hardcoded secrets. Every directory's `.gitignore` now applies, and the deepest matching pattern wins.
- **Committed env defaults.** Symfony commits `.env`, `.env.dev`, and `.env.test` and keeps secrets in the ignored `.env.local` (Next.js and Vite use the same convention). When `.gitignore` ignores `.env.local`, the other env files are committed defaults: committing them is allowed, they are scanned for secrets, and the dev and test ones report only provider keys, since Symfony generates throwaway `APP_SECRET`s there.
- **Asset-only `package.json`.** Laravel's Vite setup made the TypeScript pack add Vitest and Zod rules and no-linter findings to a PHP app. They now need TypeScript, a JavaScript framework, or no backend framework from another language.

## Consequences

- A nested `.gitignore` whose only matching pattern is a negation does not re-include a path its parent ignores (the library reports no match); the scan errs on skipping a file.
- `php.command-injection` reports shell commands built from variables wherever the value comes from, including console commands (medium, confidence 0.6).
- WordPress REST routes with `__return_true` are reported at low severity: contact forms are public on purpose.
- PHP has no type checker in the hook without PHPStan or Psalm; the `php.no-static-analysis` finding points to it.
