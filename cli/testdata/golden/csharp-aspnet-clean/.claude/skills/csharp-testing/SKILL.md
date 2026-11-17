---
name: csharp-testing
description: Write C# tests in this project - unit tests with the project's test framework, boundary, error, and cancellation cases, fakes at boundaries, WebApplicationFactory integration tests, and tests against a real database. Use when adding or fixing tests, or when a change touches business rules, endpoints, data access, or error paths.
---

# Testing

Framework: xUnit (`[Fact]`, `[Theory]` with `[InlineData]`, `Assert.Equal`, `await Assert.ThrowsAsync<T>`). Put tests in the matching test project (`<Project>.Tests`), mirror the folder of the code under test, and reuse its fixtures and builders.

## What to test

1. **Behavior through the public API,** not private members; `InternalsVisibleTo` only when a seam is truly internal.
2. **Boundaries:** null, empty strings and collections, one element, the maximum length or value, negative numbers, and non-ASCII text.
3. **Every failure:** each exception type (assert the type and the important part of the message), each validation error, not found, conflict, and unauthorized.
4. **Cancellation:** a cancelled token ends the operation with `OperationCanceledException` and leaves no partial state.
5. **Time and randomness** through `TimeProvider` (`FakeTimeProvider` from Microsoft.Extensions.TimeProvider.Testing) and injected generators, never `DateTime.Now` or sleeps.
6. **Regression first:** reproduce a bug with a failing test before fixing it.

## Endpoints

Use `WebApplicationFactory<Program>` (add `public partial class Program;` if `Program` is not visible) and its `HttpClient`. Assert status codes, headers, and the JSON body (`ReadFromJsonAsync<T>()`). Replace external services and the clock in `ConfigureTestServices`, sign in through a test authentication handler, and test that anonymous and other users' requests are rejected.

## Database

Test queries and migrations against the real engine. The EF Core in-memory provider does not enforce constraints, transactions, or SQL translation; do not use it to test data access. Reset data between tests (a transaction rolled back, or Respawn).

## How

- One behavior per test, named for it: `Create_WithEmptyName_ReturnsValidationProblem` (turn off `CA1707` for test files in `.editorconfig` if the analyzers flag the underscores).
- Arrange, act, assert, with one reason to fail. Prefer real objects and small hand-written fakes; mock only boundaries (external HTTP, email, queues, the clock), and never the class under test.
- Tests are independent and parallel-safe: no shared mutable statics, no order dependence, unique temporary files and database names.
- `async Task` tests that `await`; never `.Result` in a test.

## Prove it

Break the code and confirm a test fails, then run everything:

```sh
dotnet test
```

For one class while iterating: `dotnet test --filter-class "*ClassName"`.
