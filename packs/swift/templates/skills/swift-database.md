---
name: swift-database
description: Write safe, fast database code in this Swift server - Fluent models and migrations, bound parameters, transactions, eager loading, and indexes. Use when adding a model, query, migration, or anything that reads or writes the database.
---

# Database access

{{if has "orm" "fluent"}}Fluent{{else}}The database driver{{end}}{{if has "database" "postgres"}} on PostgreSQL{{else if has "database" "sqlite"}} on SQLite{{else if has "database" "mysql"}} on MySQL{{end}}. Follow the existing models and migrations.

## Queries

1. **Bind every value.** Use the query builder (`.filter(\.$title == title)`); in raw SQL use SQLKit interpolation with `\(bind: value)` (and `\(ident: column)` for identifiers), never `\(value)` or `\(unsafeRaw:)`.
2. **No N+1.** Eager-load relations you return (`.with(\.$owner)`), and never query inside a loop.
3. **Page every list** (`.paginate(for: req)` or a keyset cursor) and select only what you return (`.field(...)`).
4. **Scope by owner** in the query, so a missing check cannot leak another user's rows.

## Writes and transactions

- Related writes run in one transaction: `try await req.db.transaction { db in ... }`; never call external services inside it.
- Replace read-modify-write with an atomic update, and enforce uniqueness with a unique constraint in the migration, not a prior lookup.
- Models are `final class` conforming to `Model, @unchecked Sendable` as Fluent requires; keep their properties `@Field`/`@OptionalField`, and map them to `Sendable` DTOs before leaving the request.

## Migrations

- One change per `AsyncMigration` with a working `revert`; register it in `configure.swift`; never edit one that has run in production.
- Add indexes for foreign keys and columns you filter or sort by (`.unique(on:)`, or raw `CREATE INDEX` with SQLKit).
- Risky changes in steps: add an optional field, backfill in batches, then make it required.

## Test

Run model and route tests against a test database of the same engine (SQLite in memory only if production also uses SQLite); assert owner scoping and rollback on failure.
