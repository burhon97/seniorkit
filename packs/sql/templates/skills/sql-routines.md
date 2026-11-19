---
name: sql-routines
description: Write and review stored code{{if has "database" "postgres"}} in PL/pgSQL{{end}}{{if has "database" "sqlserver"}} in T-SQL{{end}}{{if has "database" "oracle"}} in PL/SQL{{end}} - functions, procedures, packages, and triggers, with error handling, transactions, safe dynamic SQL, and tests. Use when adding or changing a function, procedure, package, or trigger, or reviewing one.
---

# Stored code (functions, procedures, triggers)

Mirror the existing routines: naming, parameter prefixes (`p_`, `@`), error codes, and logging. Code in the database is harder to test, version, and roll back than app code; keep it small and deliberate.

## Rules

1. **One job per routine**, with typed parameters and a clear return. No business workflows hidden in triggers; triggers only for auditing, timestamps, or keeping derived data in step.
2. **Errors:** catch only the error you expect, and re-raise the rest. Never `WHEN OTHERS THEN NULL` or an empty `BEGIN CATCH ... END CATCH`.
3. **Transactions belong to the caller.** A routine does not commit halfway unless it is a documented batch job.
4. **Set-based, not row by row:** one `UPDATE ... FROM`/`MERGE` beats a cursor loop.
5. **Dynamic SQL** only with bind parameters and quoted identifiers (see the sql-database skill).
6. **Privileges:** run with the caller's rights by default. A routine that must run with the owner's rights is small, checks its inputs, and fixes its search path.
7. **Change routines through migrations** with `CREATE OR REPLACE`/`CREATE OR ALTER`, never by hand on a server.
{{- if has "database" "postgres"}}

## PL/pgSQL

```sql
CREATE OR REPLACE FUNCTION app.close_order(p_order_id bigint)
RETURNS void
LANGUAGE plpgsql
SECURITY INVOKER
SET search_path = app, pg_temp
AS $$
BEGIN
  UPDATE app.orders SET status = 'closed' WHERE id = p_order_id AND status = 'open';
  IF NOT FOUND THEN
    RAISE EXCEPTION 'order % is not open', p_order_id USING ERRCODE = 'P0002';
  END IF;
END;
$$;
```

- Mark functions `STABLE` or `IMMUTABLE` when true; it changes how the planner uses them.
- `SECURITY DEFINER` functions always `SET search_path` and `REVOKE EXECUTE ... FROM PUBLIC`.
- Use `RAISE EXCEPTION ... USING ERRCODE`, and `GET STACKED DIAGNOSTICS` when you log and re-raise.
{{- end}}
{{- if has "database" "sqlserver"}}

## T-SQL

```sql
CREATE OR ALTER PROCEDURE dbo.CloseOrder @OrderId int
AS
BEGIN
  SET NOCOUNT ON;
  SET XACT_ABORT ON;
  BEGIN TRY
    BEGIN TRANSACTION;
    UPDATE dbo.Orders SET Status = 'closed' WHERE Id = @OrderId AND Status = 'open';
    IF @@ROWCOUNT = 0 THROW 50001, 'Order is not open.', 1;
    COMMIT;
  END TRY
  BEGIN CATCH
    IF @@TRANCOUNT > 0 ROLLBACK;
    THROW;
  END CATCH
END;
```

- `SET NOCOUNT ON; SET XACT_ABORT ON;` at the top of every procedure.
- `THROW;` to re-raise; never swallow errors in `CATCH`.
- Dynamic SQL with `sp_executesql` and parameters; `QUOTENAME()` for names. No `xp_cmdshell`, no `TRUSTWORTHY ON`.
{{- end}}
{{- if has "database" "oracle"}}

## PL/SQL

- Put related routines in a package; keep the spec small and the body private.
- `EXECUTE IMMEDIATE ... USING` with bind variables; `DBMS_ASSERT` for names.
- Use `RAISE_APPLICATION_ERROR(-20001, 'message')` for business errors; `WHEN OTHERS` only to log and `RAISE;`.
- `BULK COLLECT` and `FORALL` instead of row-by-row loops; `AUTHID CURRENT_USER` unless the package must run with the owner's rights.
{{- end}}

## Tests

{{if has "test" "pgtap"}}Every changed routine gets pgTAP tests (`SELECT plan(n); ... SELECT * FROM finish();`), run with `pg_prove`.{{else if has "test" "tsqlt"}}Every changed procedure gets tSQLt tests (`EXEC tSQLt.NewTestClass`, `tSQLt.FakeTable`), run with `EXEC tSQLt.RunAll`.{{else if has "test" "utplsql"}}Every changed package gets utPLSQL tests (`--%suite`, `--%test`), run with `ut.run()`.{{else}}Test every changed routine against a real database (pgTAP, tSQLt, or utPLSQL, or the app's integration tests): the normal case, no rows, bad input, and the error path.{{end}}
