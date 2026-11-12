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

<!-- seniorkit:begin id=stack hash=384db6125302 -->
## Stack

- Go 1.27.0 module: binaries in `cmd/`, application code in `internal/`.
- HTTP routing: chi.
- Database access: pgx on PostgreSQL; migrations with goose.
<!-- seniorkit:end id=stack -->

<!-- seniorkit:begin id=commands hash=446dc864de37 -->
## Commands

- Test: `go test -race ./...`
- Vet: `go vet ./...`; lint: `golangci-lint run`
- Vulnerabilities: `govulncheck ./...`
- Before calling a task done, run the test, vet, and lint commands above and fix every failure.
<!-- seniorkit:end id=commands -->

<!-- seniorkit:begin id=architecture hash=585acd6e52de -->
## Architecture

- Keep handlers thin: decode and validate in the handler, business logic in a service, SQL in a repository or store package.
- Wrap errors with context (`fmt.Errorf("doing x: %w", err)`) and handle each error once: log it or return it, not both.
- Pass `context.Context` as the first parameter through every call that does I/O; never store it in a struct.
- Give every goroutine a clear exit (context cancellation or a closed channel); no fire-and-forget goroutines in request paths.
- Define interfaces where they are consumed, keep them small, and return concrete types.
- Log with `log/slog` structured fields; never log secrets, tokens, or full request bodies.
- Prefer the standard library; ask before adding a dependency.
<!-- seniorkit:end id=architecture -->

<!-- seniorkit:begin id=security hash=45593c8be8b4 -->
## Security

- Never build SQL with `fmt.Sprintf` or string concatenation; pass values as query parameters (`$1`, `$2`).
- Decode request bodies through `http.MaxBytesReader` with `DisallowUnknownFields`, then validate every field before use.
- Configure `http.Server` timeouts (`ReadHeaderTimeout`, `ReadTimeout`, `WriteTimeout`); never use bare `http.ListenAndServe`.
- Return generic error messages to clients; keep internal error details in logs.
- Never hardcode secrets or credentials; read them from env and add new variables to `.env.example`.
- Never use `math/rand` for tokens or keys (use `crypto/rand`), and never set `InsecureSkipVerify: true`.
- Never pass user input to a shell (`sh -c`); call `exec.Command` with an explicit argument list.
- Confine user-supplied file paths to a base directory with `os.Root`; never join raw input into a path.
<!-- seniorkit:end id=security -->

<!-- seniorkit:begin id=testing hash=04c00479c6b1 -->
## Testing

- Write table-driven tests for every behavior change and keep them passing under `-race`.
- Use `testify/require` for assertions that must stop the test and `assert` for the rest.
- Test handlers with `httptest`, including invalid-input and unauthorized cases.
- Test repository code against a real database (testcontainers), not mocks.
<!-- seniorkit:end id=testing -->
