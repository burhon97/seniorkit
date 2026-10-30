---
name: typescript-db-migration
description: Change the database schema and write a migration safely in this TypeScript project. Use when adding, changing, or removing tables, columns, indexes, or relations.
---

# Change the database schema

ORM: prisma. Never edit a migration that has already been applied anywhere; add a new one.

## Create the migration

1. Edit `prisma/schema.prisma`.
2. Generate the migration and review the SQL it wrote before going further:
   ```sh
   npx prisma migrate dev --name <short_description>
   ```
3. Commit the schema change and the new `prisma/migrations/*` folder together.
4. Deploys apply migrations with `npx prisma migrate deploy`; never use `prisma db push` against a shared database.

## Make it safe to deploy

Old and new application versions run side by side during a deploy, so every migration must work with both:

1. **Add, don't change.** Add optional columns or ones with a default; backfill separately; make them required in a later migration.
2. **Rename or drop in phases:** add the new column, write to both, switch reads, then drop the old one in a later release. The generated SQL for a rename is often a drop plus an add, which loses data; rewrite it.
3. **Large tables:** create indexes concurrently and avoid table rewrites; edit the generated SQL if needed.

## Check it

1. Apply the migration to a fresh local database and to one with existing data.
2. Update the code that reads the changed tables; the types change with the schema, so the typecheck finds most call sites.
3. Run:
   ```sh
   pnpm typecheck
   pnpm test
   ```
