---
name: kotlin-database
description: Write safe, fast database code in this Kotlin service - bound parameters, transactions, migrations, N+1 avoidance, and blocking I/O off the event loop. Use when adding a query, entity, table, repository, or migration.
---

# Database access

Exposed on PostgreSQL. Follow the existing repositories and migrations.

## Queries

1. **Bind every value.** Use the DSL (`Notes.selectAll().where { Notes.owner eq owner }`); in `exec()` pass arguments, never `$` templates. Column and sort names from input go through an allowlist.
2. **No N+1.** Join or batch-load related rows (`inList`), never query inside a loop.
3. **Page every list** (`limit` with a keyset cursor) and select only the columns you return.
4. **Scope by owner** in the query, so a missing check cannot leak another user's rows.

## Writes and transactions

- Wrap related writes in one `newSuspendedTransaction(Dispatchers.IO) { }` (or `transaction { }` on an IO thread); never call external HTTP inside it.
- Replace read-modify-write with an atomic update or optimistic locking (`@Version`), and let unique indexes enforce uniqueness.
- JDBC is blocking: run it on `Dispatchers.IO`, never on Ktor's event loop.

## Migrations

- One change per migration; never edit one that has run in production, and never let the ORM create the schema (`ddl-auto=validate`).
- Index every foreign key and every column you filter or sort by.
- Risky changes in steps: add nullable, backfill in batches, then enforce; drop or rename only after the code stops using the old column.

## Test

Run repository tests against the real engine; assert owner scoping, rollback on failure, and the number of queries on list endpoints.
