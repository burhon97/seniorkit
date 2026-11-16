---
name: java-db-migration
description: Write and apply a database schema migration safely in this Java project with Flyway or Liquibase. Use when adding, changing, or removing tables, columns, indexes, or constraints.
---

# Write a database migration

Migrations: {{facet "migrations"}}. Never edit a migration that has already been applied anywhere; add a new one. Never let Hibernate change the schema (`ddl-auto` must be `validate` or `none` outside tests).

## Create it
{{- if has "migrations" "flyway"}}

Add the next versioned file in `src/main/resources/db/migration`, named like the existing ones: `V<next>__short_description.sql`. Write plain SQL for the production database, one change per file. Data backfills go in their own migration.
{{- else if has "migrations" "liquibase"}}

Add a new changeset (unique `id` and `author`) in a new file included from the master changelog; give every changeset a `rollback` block. Data backfills go in their own changeset.
{{- else}}

Use the project's migration tool and naming scheme, and write both the forward and the rollback step.
{{- end}}

Update the entity or mapping in the same change so the application still validates against the schema.

## Make it safe to deploy

Old and new application versions run side by side during a deploy, so every migration must work with both:

1. **Add, don't change.** Add a nullable column or one with a default; backfill in a separate step; add `NOT NULL` in a later migration.
2. **Rename or drop in phases** (expand, migrate code, contract): add the new column, write to both, switch reads, then drop the old one in a later release.
3. **Indexes on large tables:** {{if has "database" "postgres"}}`CREATE INDEX CONCURRENTLY` in a migration that runs outside a transaction{{else}}create them online, outside peak traffic{{end}}.
4. **No logic that assumes a small or empty table**, and no locks held while calling the application.

## Check it

1. Apply it to a fresh database and to a copy of the current schema; both must succeed.
2. Run the repository tests against the real engine{{if has "test" "testcontainers"}} with Testcontainers{{end}}: `{{jvm "verify" "check"}}`.
