<!-- seniorkit:begin id=intro hash=376a47bf52b8 -->
# AGENTS.md

Project guidance for AI coding agents. Blocks between `seniorkit` markers are managed by
SeniorKit (`seniorkit update`); add your own rules outside them and they are kept.
<!-- seniorkit:end id=intro -->

<!-- seniorkit:begin id=communication hash=7f01d9ae4564 -->
## Communication

- Keep replies short and clear: lead with the result, then only what the user needs to decide or do.
- Use plain words; explain any technical term in a few words. No filler, and do not repeat the question or earlier answers.
- Prefer a short list or table over long paragraphs; show code or command output only when it matters.
<!-- seniorkit:end id=communication -->

<!-- seniorkit:begin id=stack hash=5ea637adca3c -->
## Stack

- SQL (postgres); migrations with dbmate.
- Database tests: pgTAP (`pg_prove`).
<!-- seniorkit:end id=stack -->

<!-- seniorkit:begin id=commands hash=c9df5d0f223a -->
## Commands

- Lint SQL: `sqlfluff lint path/to/file.sql` (fix layout with `sqlfluff fix`).
<!-- seniorkit:end id=commands -->

<!-- seniorkit:begin id=architecture hash=5e4aa87e076d -->
## Architecture

- Change the schema only with a new migration; never edit one that has run. Keep each migration safe on a live database: add columns nullable or with a default, backfill in batches, and split renames and drops into expand-then-contract steps.
- On tables with data, create indexes `CONCURRENTLY`, add foreign keys and checks `NOT VALID` then `VALIDATE`, and set `lock_timeout` in migrations so a blocked DDL fails fast instead of queueing every query.
- Let the database enforce the data: primary keys, `NOT NULL`, foreign keys (with an index on the referencing column), `UNIQUE`, and `CHECK`; use `NUMERIC` for money and time-zone-aware timestamps.
- Name the columns you read and write (no `SELECT *` in views, procedures, or app queries), and check new queries on large tables with `EXPLAIN` before they ship.
- In functions and procedures, handle only the errors you expect and re-raise the rest (no `WHEN OTHERS THEN NULL` or empty CATCH), keep transactions with the caller, and keep business logic out of triggers.
<!-- seniorkit:end id=architecture -->

<!-- seniorkit:begin id=security hash=acb034faf8f6 -->
## Security

- Never build SQL by concatenating input: bind values (`USING`, `sp_executesql` parameters, bind variables) and quote identifiers with `format('%I')`, `QUOTENAME()`, or `DBMS_ASSERT`.
- Never give the application role superuser/DBA rights, write access `TO PUBLIC`, or `GRANT ALL`; grant each role only what it uses, and give every `SECURITY DEFINER` function `SET search_path`.
- Never write passwords or keys in SQL scripts, seeds, or migrations; take them from the migration tool's variables or a secret manager.
<!-- seniorkit:end id=security -->

<!-- seniorkit:begin id=testing hash=6b68e6d03ee6 -->
## Testing

- Add or update pgTAP tests for every changed function, procedure, view, or constraint, including the error paths.
- Run every new migration up (and down, if it has one) on a copy of the database with realistic data, and check new queries against real data volumes.
<!-- seniorkit:end id=testing -->
