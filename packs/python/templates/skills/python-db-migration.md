---
name: python-db-migration
description: Write and apply a database schema migration safely in this Python project. Use when adding, changing, or removing tables, columns, indexes, or constraints.
---

# Write a database migration

Migrations: {{facet "migrations"}}. Never edit a migration that has already been applied anywhere; add a new one.

## Create it

{{- if has "migrations" "django"}}

Change the model, then generate and review the migration:

```sh
{{py "python manage.py makemigrations"}}
{{py "python manage.py sqlmigrate <app> <number>"}}
```

Read the generated SQL before committing. Data changes go in a separate `RunPython` migration with a reverse function.
{{- else if has "migrations" "alembic"}}

Change the model, then autogenerate and review the revision:

```sh
{{py "alembic revision --autogenerate -m \"short description\""}}
```

Autogenerate misses renames and some type changes: read `upgrade()` and `downgrade()` and fix them by hand. Both must work.
{{- else}}

Use the project's migration tool and naming scheme; write both the upgrade and the downgrade step.
{{- end}}

## Make it safe to deploy

Old and new application versions run side by side during a deploy, so every migration must work with both:

1. **Add, don't change.** Add a nullable column or one with a default; backfill in a separate step; make it `NOT NULL` in a later migration.
2. **Rename or drop in phases** (expand → migrate code → contract): add the new column, write to both, switch reads, then drop the old one in a later release.
3. **Indexes on large tables:** create them concurrently{{if has "migrations" "django"}} (`AddIndexConcurrently` in a non-atomic migration){{else if has "migrations" "alembic"}} (`postgresql_concurrently=True` inside `op.get_context().autocommit_block()`){{end}}.
4. **No data-dependent logic** that assumes a table is small or empty.

## Check it

1. Apply it, roll it back, and apply it again against a local database; all three must succeed.
2. Update the code that reads the changed tables.
3. Run the tests against a real database: `{{py "pytest"}}`.
