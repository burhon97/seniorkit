---
name: go-testing
description: Write production-grade Go tests in this service - table-driven tests, httptest handlers, real-database integration tests, fakes at boundaries, fuzzing, and the race detector. Use when adding or fixing tests for handlers, services, repositories, or concurrent code.
---

# Testing

{{if has "test" "testify"}}The project uses testify; use `require` for preconditions and `assert` for checks, as the existing tests do. {{end}}Put tests in the same package directory and reuse existing helpers and fixtures.

## Layers

1. **Services:** table-driven unit tests with fakes for interfaces at the boundary (repository, clock, external client). Define the interface where it is consumed.
2. **Handlers:** `httptest.NewRecorder` + the real router; assert status, body, and headers.
3. **Repositories:** integration tests against a real {{if has "database" "postgres"}}Postgres{{else if has "database" "mysql"}}MySQL{{else}}database of the production engine{{end}} (Docker or Testcontainers), gated by a build tag or `testing.Short()`. Each test isolates its data (transaction rollback or unique ids).

## Table-driven pattern

```go
tests := []struct {
    name    string
    in      CreateItem
    wantErr error
}{
    {"valid", CreateItem{Name: "a"}, nil},
    {"empty name", CreateItem{}, ErrInvalid},
}
for _, tt := range tests {
    t.Run(tt.name, func(t *testing.T) {
        t.Parallel()
        err := svc.Create(t.Context(), tt.in)
        if !errors.Is(err, tt.wantErr) {
            t.Fatalf("got %v, want %v", err, tt.wantErr)
        }
    })
}
```

## Cases every handler needs

Success with exact response shape; each invalid input; unauthenticated; another user's resource; not found; conflict; and a dependency failure mapped to 500.

## Rules

- Test behavior through exported APIs; no assertions on private fields.
- Use `t.Context()`, `t.TempDir()`, `t.Setenv()`, and `t.Cleanup()` instead of manual setup.
- Never `time.Sleep` to wait; synchronize with channels or poll with a deadline.
- Fuzz parsers and validators (`func FuzzX(f *testing.F)`).

## Prove it

Break the code and confirm a test fails. Run:
```sh
go test -race ./...
go vet ./...
```
