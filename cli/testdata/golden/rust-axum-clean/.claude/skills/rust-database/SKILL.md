---
name: rust-database
description: Write and review database code in this Rust project - bound parameters, connection pools, transactions, migrations, mapping rows to types, N+1 queries, and tests against a real database. Use when adding or changing queries, schema, migrations, or repositories.
---

# Database

Library: SQLx (async, `query_as::<_, T>` / `query!` macros, `PgPool`/`SqlitePool`) on SQLite.

## Rules

1. **Bind every value.** `sqlx::query("SELECT ... WHERE id = ?").bind(id)` or the checked `query!`/`query_as!` macros (keep `.sqlx/` from `cargo sqlx prepare` committed for offline builds). Never `format!` a query. Dynamic sort columns and table names come from an allowlist `match`.
2. **One pool,** created at startup with a max size, acquire timeout, and statement timeout, shared through application state. Never open a connection per request.
3. **Transactions** for multi-statement writes: `let mut tx = pool.begin().await?; ... tx.commit().await?;` (dropped without commit = rolled back). Keep them short and never hold one across an external HTTP call.
4. **Concurrency:** use unique constraints and `INSERT ... ON CONFLICT` (or check the affected row count) instead of read-then-write; optimistic locking with a version column where updates race.
5. **Map rows to types** (`#[derive(FromRow)]` or the library's equivalent) with explicit column lists, never `SELECT *` into a struct that may drift. Store time as `timestamptz` / UTC (`time::OffsetDateTime` or `chrono::DateTime<Utc>`), money as integers or `numeric`.
6. **No N+1:** load related rows with a join or `WHERE id = ANY($1)` / `IN (...)`, not a query per item. Paginate with a capped limit (keyset pagination for large tables).
7. **Errors:** map "not found" (`RowNotFound` / `Option`) and unique violations to domain errors; never send driver errors to clients.

## Migrations

`sqlx migrate add -r <name>` creates up and down files in `migrations/`; `sqlx::migrate!()` embeds them and runs them at startup or in a deploy step. Never edit an applied migration. Make changes backward compatible (expand, migrate data, then contract) so the old and new versions can run during a deploy; add indexes concurrently on large Postgres tables.

## Tests

Use `#[sqlx::test]`: each test gets a fresh database with migrations applied (set `DATABASE_URL` to a test server). Cover not found, unique violations, and rollback on failure.
