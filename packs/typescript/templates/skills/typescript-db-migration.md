---
name: typescript-db-migration
description: Change the database schema and write a migration safely in this TypeScript project. Use when adding, changing, or removing tables, columns, indexes, or relations.
---

# Change the database schema

ORM: {{facet "orm"}}. Never edit a migration that has already been applied anywhere; add a new one.

## Create the migration

{{- if has "orm" "prisma"}}

1. Edit `prisma/schema.prisma`.
2. Generate the migration and review the SQL it wrote before going further:
   ```sh
   npx prisma migrate dev --name <short_description>
   ```
3. Commit the schema change and the new `prisma/migrations/*` folder together.
4. Deploys apply migrations with `npx prisma migrate deploy`; never use `prisma db push` against a shared database.
{{- else}}

1. Edit the Drizzle schema file(s).
2. Generate the migration and review the SQL it wrote before going further:
   ```sh
   npx drizzle-kit generate
   ```
3. Commit the schema change and the generated migration together.
4. Apply migrations with `npx drizzle-kit migrate`; never use `drizzle-kit push` against a shared database.
{{- end}}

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
   {{if has "script" "typecheck"}}{{run "typecheck"}}{{else}}npx --no-install tsc --noEmit{{end}}
   {{if has "script" "test"}}{{run "test"}}{{end}}
   ```
