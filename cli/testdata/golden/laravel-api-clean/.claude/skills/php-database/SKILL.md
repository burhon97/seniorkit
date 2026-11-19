---
name: php-database
description: Write safe, fast database code in this PHP project - bound parameters, migrations, transactions, eager loading, and indexes. Use when adding a query, model, entity, migration, or anything that reads or writes the database.
---

# Database access

Eloquent and Laravel migrations on PostgreSQL. Follow the existing models, repositories, and migrations.

## Queries

1. **Bind every value.** Use the query builder; in `DB::select`, `whereRaw`, `orderByRaw`, and friends pass `?` bindings as the second argument. Column and sort names from input go through an allowlist.
2. **No N+1.** Eager-load with `with()`/`load()`, and turn on `Model::preventLazyLoading(! app()->isProduction())`.
3. **Select what you use**, paginate lists (`paginate()`/`cursorPaginate()`), and stream large exports (`lazy()`, `chunkById()`).
4. **Scope by owner** in the query (`where('user_id', $user->id)`), so a missing check cannot leak another user's rows.

## Writes

- Multi-step changes run in one transaction (`DB::transaction(fn () => ...)`); never call external services inside it.
- Replace read-modify-write with an atomic update (`increment()`, `UPDATE ... SET n = n - 1 WHERE n > 0`) or a lock (`lockForUpdate()`); enforce uniqueness with a unique index, not a prior `exists()` check.
- Mass assignment: list `$fillable` and pass validated data only.

## Migrations

- One change per migration, generated with `php artisan make:migration`; never edit one that has run in production.
- Add an index for every foreign key and every column you filter or sort by.
- Make risky changes in steps: add a nullable column, backfill in batches, then enforce; rename or drop only after the code stops using the old name.

## Test

Run the queries against a real database of the same engine (`RefreshDatabase`, factories); assert the owner scoping, the transaction rollback, and the query count on list endpoints.
