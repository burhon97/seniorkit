---
name: go-db-migration
description: Write and apply a database schema migration safely in this Go service. Use when adding, changing, or removing tables, columns, indexes, or constraints.
---

# Write a database migration

Migrations: goose. Never edit a migration that has already been applied anywhere; add a new one.

## Create it

```sh
goose -dir migrations create <short_description> sql
```

Fill in both `-- +goose Up` and `-- +goose Down`. Wrap multi-statement changes in `-- +goose StatementBegin` / `StatementEnd` when they contain semicolons inside functions.

## Make it safe to deploy

Old and new application versions run side by side during a deploy, so every migration must work with both:

1. **Add, don't change.** Add a nullable column or one with a default; backfill in a separate step; make it `NOT NULL` in a later migration.
2. **Rename or drop in phases** (expand → migrate code → contract): add the new column, write to both, switch reads, then drop the old one in a later release.
3. **Indexes on large tables:** `CREATE INDEX CONCURRENTLY` (outside a transaction: add `-- +goose NO TRANSACTION`).
4. **Constraints on large tables:** add as `NOT VALID`, then `VALIDATE CONSTRAINT` separately.
5. **No data-dependent logic** that assumes a table is small or empty.

## Check it

1. Apply it, roll it back, and apply it again against a local database; all three must succeed.
2. Update the queries and the structs that read the changed tables.
3. Run the repository tests against a real database, then `go test -race ./...`.
