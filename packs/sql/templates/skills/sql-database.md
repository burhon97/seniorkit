---
name: sql-database
description: Write and review SQL{{if facet "database"}} for {{facet "database"}}{{end}} - safe migrations on a live database, constraints, indexes, query plans, parameterized dynamic SQL, and least-privilege roles{{if has "framework" "dbt"}}, plus dbt models and tests{{end}}. Use when adding or changing a migration, schema, view, query, or seed, or reviewing one.
---

# SQL and migrations

Find the closest existing migration or query and mirror its naming, style, and tooling{{if facet "migrations"}} ({{facet "migrations"}}){{end}}. A migration runs once, on production data, while the app is serving traffic: write it for that.

## Migrations

1. **Never edit a migration that has run** anywhere but your machine; add a new one.
2. **Expand, then contract.** Add the new column or table, deploy code that writes both, backfill, switch reads, and only then drop the old one in a later migration. A rename is an add plus a drop.
3. **New columns** are nullable or have a constant default. Add `NOT NULL` after the backfill.
4. **Backfill in batches** (`UPDATE ... WHERE id BETWEEN ...`), not one statement over millions of rows.
5. **A down migration**, if the tool has them, really undoes the up one; data-destroying steps say so in a comment.
{{- if has "database" "postgres"}}
6. **PostgreSQL locks:**
   - `CREATE INDEX CONCURRENTLY` on tables with data, in its own migration outside a transaction.
   - Add foreign keys and checks with `NOT VALID`, then `VALIDATE CONSTRAINT` in a second step.
   - Start risky DDL with `SET lock_timeout = '5s';` so it fails instead of blocking every query.
{{- end}}
{{- if has "database" "mysql"}}
6. **MySQL:** most `ALTER TABLE` on big tables rebuilds them; use `ALGORITHM=INSTANT`/`INPLACE, LOCK=NONE` where allowed, or an online tool (gh-ost, pt-online-schema-change).
{{- end}}

## Schema

- Primary key on every table; `NOT NULL` unless a value can really be missing.
- Foreign keys for every reference, with an index on the referencing column.
- `UNIQUE` and `CHECK` constraints for the rules the data must always follow; the app checks too, the database is the last line.
- Money in `NUMERIC`/`DECIMAL` (or integer cents), never `FLOAT`/`REAL`. Time as {{if has "database" "postgres"}}`timestamptz`{{else}}a time-zone-aware type, or UTC by convention{{end}}.
- Name things consistently with the existing schema (singular or plural tables, `snake_case`, `_id` suffixes).

## Queries

- List columns; no `SELECT *` in views, procedures, or application queries.
- Check a new query on a large table with `EXPLAIN{{if has "database" "postgres"}} (ANALYZE, BUFFERS){{end}}`: look for sequential scans, sorts, and row estimates far from reality.
- Filter and join on indexed columns; an index on `(a, b)` serves `WHERE a = ?` but not `WHERE b = ?`.
- Paginate with a key (`WHERE id > :last ORDER BY id LIMIT 50`) rather than large `OFFSET`s.
- Keep transactions short; never wait for user input or a network call inside one.

## Security

- **Bind every value.** Dynamic SQL uses parameters and quoted identifiers only:
{{- if has "database" "postgres"}}
  - PL/pgSQL: `EXECUTE format('SELECT * FROM %I WHERE id = $1', tbl) USING id;` (`%I` identifiers, `%L` literals, never `%s`).
{{- end}}
{{- if has "database" "sqlserver"}}
  - T-SQL: `EXEC sp_executesql N'SELECT ... WHERE id = @id', N'@id int', @id = @id;` and `QUOTENAME(@table)`.
{{- end}}
{{- if has "database" "oracle"}}
  - PL/SQL: `EXECUTE IMMEDIATE 'SELECT ... WHERE id = :1' INTO v USING p_id;` and `DBMS_ASSERT.SIMPLE_SQL_NAME(p_table)`.
{{- end}}
  - Never `'...' || variable` or `'...' + @variable` into the statement text.
- **Least privilege:** the app's role owns or uses only its schema; no superuser/DBA/sysadmin, no `GRANT ALL`, no write access `TO PUBLIC`.
- **No secrets in SQL files:** user passwords come from the migration tool's variables or a secret manager.
- Personal data: only the columns needed, encrypted or hashed where it must be, and never copied into logs or test fixtures.
{{- if has "framework" "dbt"}}

## dbt

- Reference models with `{{"{{"}} ref('model') {{"}}"}}` and raw tables with `{{"{{"}} source('src', 'table') {{"}}"}}`; never hardcode a schema.
- Layers: staging (`stg_`, one per source table, rename and cast only), intermediate, then marts.
- Every model has a description and `unique` + `not_null` tests on its key in its YAML; add `relationships` and `accepted_values` where they hold.
- Large tables are `incremental` with a `unique_key`; check `is_incremental()` branches with a full refresh too.
- Run `dbt build --select state:modified+` before committing.
{{- end}}

## Before you finish

- [ ] New migration, not an edited one; safe while the app keeps running.
- [ ] Constraints and indexes for the new columns.
- [ ] No concatenated dynamic SQL, broad grants, or passwords.
{{- if has "lint" "sqlfluff"}}
- [ ] `sqlfluff lint` passes.
{{- end}}
- [ ] Ran the migration up (and down) on a copy of the database.
