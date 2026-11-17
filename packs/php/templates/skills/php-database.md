---
name: php-database
description: Write safe, fast database code in this PHP project - bound parameters, migrations, transactions, eager loading, and indexes. Use when adding a query, model, entity, migration, or anything that reads or writes the database.
---

# Database access

{{if has "orm" "eloquent"}}Eloquent and Laravel migrations{{else if has "orm" "doctrine"}}Doctrine ORM and Doctrine Migrations{{else if has "framework" "wordpress"}}`$wpdb` and the WordPress options and meta APIs{{else}}PDO{{end}}{{if has "database" "postgres"}} on PostgreSQL{{else if has "database" "mysql"}} on MySQL{{else if has "database" "sqlite"}} on SQLite{{end}}. Follow the existing models, repositories, and migrations.

## Queries

1. **Bind every value.** {{if has "orm" "eloquent"}}Use the query builder; in `DB::select`, `whereRaw`, `orderByRaw`, and friends pass `?` bindings as the second argument.{{else if has "orm" "doctrine"}}Use the QueryBuilder or DQL with `:name` placeholders and `setParameter()`; raw SQL goes through `executeQuery($sql, $params)`.{{else if has "framework" "wordpress"}}Wrap every query in `$wpdb->prepare()` with `%s`, `%d`, `%f`, and `%i` (identifiers); prefer `$wpdb->insert()`, `update()`, and `delete()`.{{else}}Use `prepare()` and `execute([...])`; set `PDO::ATTR_ERRMODE` to exceptions and `ATTR_EMULATE_PREPARES` to false.{{end}} Column and sort names from input go through an allowlist.
2. **No N+1.** {{if has "orm" "eloquent"}}Eager-load with `with()`/`load()`, and turn on `Model::preventLazyLoading(! app()->isProduction())`.{{else if has "orm" "doctrine"}}Fetch-join the relations you read (`->leftJoin('i.lines', 'l')->addSelect('l')`).{{else}}Fetch related rows in one query, never inside a loop.{{end}}
3. **Select what you use**, paginate lists ({{if has "orm" "eloquent"}}`paginate()`/`cursorPaginate()`{{else}}`LIMIT` with a cursor{{end}}), and stream large exports ({{if has "orm" "eloquent"}}`lazy()`, `chunkById()`{{else}}iterate in batches{{end}}).
4. **Scope by owner** in the query (`where('user_id', $user->id)`), so a missing check cannot leak another user's rows.

## Writes

- Multi-step changes run in one transaction ({{if has "orm" "eloquent"}}`DB::transaction(fn () => ...)`{{else if has "orm" "doctrine"}}`$em->wrapInTransaction(...)`{{else}}`beginTransaction()`/`commit()`{{end}}); never call external services inside it.
- Replace read-modify-write with an atomic update (`increment()`, `UPDATE ... SET n = n - 1 WHERE n > 0`) or a lock (`lockForUpdate()`); enforce uniqueness with a unique index, not a prior `exists()` check.
{{- if has "orm" "eloquent"}}
- Mass assignment: list `$fillable` and pass validated data only.
{{- end}}

## Migrations
{{- if has "framework" "wordpress"}}

- Create or change tables with `dbDelta()` in the activation hook, keyed by a stored schema version option; prefix tables with `$wpdb->prefix`.
{{- else}}

- One change per migration, generated with {{if has "orm" "eloquent"}}`php artisan make:migration`{{else if has "orm" "doctrine"}}`bin/console make:migration`{{else}}the project's migration tool{{end}}; never edit one that has run in production.
- Add an index for every foreign key and every column you filter or sort by.
- Make risky changes in steps: add a nullable column, backfill in batches, then enforce; rename or drop only after the code stops using the old name.
{{- end}}

## Test

Run the queries against a real database of the same engine{{if has "framework" "laravel"}} (`RefreshDatabase`, factories){{end}}; assert the owner scoping, the transaction rollback, and the query count on list endpoints.
