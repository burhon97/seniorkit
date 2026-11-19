---
name: php-database
description: Write safe, fast database code in this PHP project - bound parameters, migrations, transactions, eager loading, and indexes. Use when adding a query, model, entity, migration, or anything that reads or writes the database.
---

# Database access

Doctrine ORM and Doctrine Migrations. Follow the existing models, repositories, and migrations.

## Queries

1. **Bind every value.** Use the QueryBuilder or DQL with `:name` placeholders and `setParameter()`; raw SQL goes through `executeQuery($sql, $params)`. Column and sort names from input go through an allowlist.
2. **No N+1.** Fetch-join the relations you read (`->leftJoin('i.lines', 'l')->addSelect('l')`).
3. **Select what you use**, paginate lists (`LIMIT` with a cursor), and stream large exports (iterate in batches).
4. **Scope by owner** in the query (`where('user_id', $user->id)`), so a missing check cannot leak another user's rows.

## Writes

- Multi-step changes run in one transaction (`$em->wrapInTransaction(...)`); never call external services inside it.
- Replace read-modify-write with an atomic update (`increment()`, `UPDATE ... SET n = n - 1 WHERE n > 0`) or a lock (`lockForUpdate()`); enforce uniqueness with a unique index, not a prior `exists()` check.

## Migrations

- One change per migration, generated with `bin/console make:migration`; never edit one that has run in production.
- Add an index for every foreign key and every column you filter or sort by.
- Make risky changes in steps: add a nullable column, backfill in batches, then enforce; rename or drop only after the code stops using the old name.

## Test

Run the queries against a real database of the same engine; assert the owner scoping, the transaction rollback, and the query count on list endpoints.
