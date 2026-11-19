# ADR-0028: SQL add-on pack

- Status: accepted
- Date: 2026-11-18

## Context

SQL lives in projects of every stack (migrations, schema files, sqlc queries) and in repositories of its own: stored procedures, database tooling, and dbt models. The language packs already cover SQL built in application code; the SQL text itself, the safety of migrations on a live database, and stored code in PL/pgSQL, T-SQL, and PL/SQL had no rules or checks. Dialects differ enough (dynamic SQL, error handling, privileges) that one set of generic rules would mislead.

## Decision

- **An add-on pack** (ADR 0027): it applies on `**/*.sql`, Oracle package files (`.pks`, `.pkb`, `.pls`, `.plb`), or `dbt_project.yml`, next to the main pack or alone.
- **Dialects share the `database` facet** with the language packs, so a Go service on pgx and its `.sql` migrations both say `postgres`, and dialect-specific rules (`CONCURRENTLY`, `SECURITY DEFINER`) follow either. The `.sqlfluff` dialect counts first; otherwise markers in the SQL (`LANGUAGE plpgsql`, `TIMESTAMPTZ`; `ENGINE=InnoDB`; `GO`, `[dbo].`; `VARCHAR2`, `EXECUTE IMMEDIATE`; `AUTOINCREMENT`). Warehouses (Snowflake, BigQuery, Redshift, DuckDB) come only from `.sqlfluff`. `sql_code: routines` marks stored functions, procedures, packages, or triggers and adds the `sql-routines` skill and its rules.
- **Rules stay out of the way of language packs.** The stack line only appears when no language pack names the stack (or with routines or dbt); the dynamic-SQL rule (bind values with `USING`, `sp_executesql`, `DBMS_ASSERT`) only with stored code, since the language packs already forbid concatenated SQL in application code.
- **Verify.** `sqlfluff lint` on the project's `.sql` files, only with a sqlfluff config (`.sqlfluff`, `pyproject.toml`, or `setup.cfg`), which names the dialect; a pre-commit entry alone does not count, as sqlfluff then has no dialect. Not for dbt projects: the dbt templater needs a warehouse connection, so they lint in CI. squawk is detected for rules and `seniorkit run` but not run by the hook, because it reports on every historic migration and projects run it on changed files only.
- **Checks (14), tuned on real projects:**
  - Strings are matched with `''` escapes and never across lines, so a quote that closes one string does not open the next.
  - Concatenated T-SQL needs a SQL keyword in the string (`SELECT`, `INSERT INTO`, `UPDATE x SET`, `FROM`, ...); `'Update type: ' + @x` messages in Ola Hallengren's scripts had matched on "Update".
  - Dynamic-SQL findings are medium with 0.6 confidence: DBA tools (First Responder Kit, tSQLt, utPLSQL) concatenate internal values, which cannot be told apart from caller input by a pattern.
  - `SECURITY DEFINER` skips MySQL's `SQL SECURITY DEFINER`; `TO PUBLIC` grants skip functions, schemas, and sequences (supabase grants `ALL ON FUNCTION ... TO PUBLIC`); `TRUSTWORTHY ON` skips strings and comments.
  - Passwords in local and sample setups (`hack/`, `dev/`, `docker-entrypoint-initdb.d/`, `samples/`, `examples/`) are not reported.
  - Money columns are `price`, `amount`, `balance`, `salary`, `fee`; `cost` and `total` were query-plan costs and row counts.
  - A blocking `CREATE INDEX` is low and skipped in a migration that creates a table, since a new table is empty; it is reported on every historic migration otherwise.
  - Line anchors use `[ \t]*`, not `\s*`, which had matched across blank lines and reported the line above.
- **Monorepo roots.** An add-on pack no longer makes the root a workspace when every file it matched is inside a package (`api/migrations/*.sql`); root-level files of its own (`scripts/`, `db/`) still do.
- **Release gate.** SC28 selects fixtures by `sql_code: routines` and requires at least 10 SQL issue types.

## Consequences

- The hook was tested end to end in Docker: on a PostgreSQL repository with dbmate migrations, pgTAP tests, and a `.sqlfluff` config, a clean commit passes and a badly formatted query blocks it.
- Existing fixtures with migrations (Go, Rust, Spring) now also get the `sql-database` skill and the migration-safety rules.
- Checks see one file at a time: `unless` (no `CONCURRENTLY`, no `SET search_path`) applies to the whole file, so a file with one safe and one unsafe function is not reported.
