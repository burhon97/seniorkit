---
name: csharp-efcore
description: Work with Entity Framework Core in this project like a senior engineer - DbContext lifetime, queries that do not over-fetch, tracking, transactions, concurrency tokens, and safe migrations. Use when adding or changing entities, queries, the DbContext, or the database schema.
---

# Entity Framework Core

Database: {{if has "database" "postgres"}}PostgreSQL (Npgsql){{else if has "database" "sqlserver"}}SQL Server{{else if has "database" "sqlite"}}SQLite{{else if has "database" "mysql"}}MySQL{{else}}see the provider in the project file{{end}}. Find the `DbContext`, its configuration classes (`IEntityTypeConfiguration<T>`), and the existing migrations before changing anything.

## Context and lifetime

- Register with `AddDbContext` (scoped, one per request). Singletons and background services use `IDbContextFactory<T>` and dispose each context; a `DbContext` is not thread-safe, so never share one across parallel tasks.
- Configure entities in `IEntityTypeConfiguration<T>` classes: keys, required fields, maximum lengths, indexes, and relationships. Do not rely on conventions for string lengths.
- Turn on `EnableSensitiveDataLogging` only in Development.

## Queries

1. Reads use `AsNoTracking()` and `Select` to a DTO, which fetches only the needed columns.
2. Avoid N+1: load related data with `Include` or a projection, never by querying inside a loop. Use `AsSplitQuery()` when several collections multiply the rows.
3. Page with `OrderBy` plus `Skip`/`Take` (or keyset paging on large tables) and cap the page size.
4. Every call is async with the `CancellationToken`: `ToListAsync(ct)`, `FirstOrDefaultAsync(ct)`, `SaveChangesAsync(ct)`.
5. Bulk changes use `ExecuteUpdateAsync` and `ExecuteDeleteAsync`, not loading every row.
6. Raw SQL only through `FromSql($"... {value}")` or `SqlQuery`, which turn the values into parameters; never `FromSqlRaw` with input.

## Writes

- One `SaveChangesAsync` per unit of work is already a transaction; use `BeginTransactionAsync` only to span several, and never call an external service inside it.
- Add a concurrency token (`[Timestamp] byte[] RowVersion`{{if has "database" "postgres"}} or Npgsql's `xmin` with `IsRowVersion()`{{end}}) to entities edited concurrently, and turn `DbUpdateConcurrencyException` into 409.
- Set audit fields (created and updated times from `TimeProvider`) in one place, an interceptor or `SaveChanges` override.

## Migrations

Never edit a migration that has been applied anywhere; add a new one.

```sh
dotnet ef migrations add AddItemQuantity --project <data project> --startup-project <app project>
dotnet ef migrations script --idempotent   # review the SQL before it ships
```

Read the generated migration: it must do what you meant and nothing else (a rename must not become drop and add). Keep deploys safe while old and new versions run side by side: add nullable columns or ones with defaults, backfill separately, add `NOT NULL` later, and rename or drop in phases. Apply migrations with a script or bundle in the deploy pipeline, not `Database.Migrate()` on every app start, and never `EnsureCreated` outside tests.

## Check it

Apply the migration to an empty database and to a copy of the current schema, then run the tests against the real engine{{if has "test" "testcontainers"}} with Testcontainers{{end}}: `dotnet test`.
