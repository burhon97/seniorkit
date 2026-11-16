---
name: java-testing
description: Write production-grade Java tests in this service with JUnit 5 - unit tests, framework slice tests, real-database integration tests, AssertJ, and Mockito only at boundaries. Use when adding or fixing tests for controllers, services, repositories, or jobs.
---

# Testing

Runner: JUnit 5. Put tests in `src/test/java` under the same package as the code, and reuse the existing base classes, fixtures, and builders.

## Layers

1. **Services:** plain unit tests with constructor-injected fakes or Mockito mocks for boundaries only (clock, external APIs, mail). Never mock the class under test or value objects.
2. **Endpoints:** `@WebMvcTest(ItemController.class)` with `MockMvc` and `@MockitoBean` services; assert status, JSON body (`jsonPath`), and side effects.
3. **Database:** run repositories against the production engine with Testcontainers (`@Container` with `@ServiceConnection` or a shared container), not H2. Each test cleans up or runs in a rolled-back transaction.

## Cases every endpoint needs

Success with the exact response shape; each invalid field; unauthenticated (401); another user's resource (403/404); not found; conflict; and a downstream failure returning a generic 500.

## How

- AssertJ (`assertThat(...)`) for readable assertions; `assertThatThrownBy` for exceptions.
- `@ParameterizedTest` with `@CsvSource` or `@MethodSource` for input variations, with readable names.
- Inject a `Clock` instead of calling `LocalDateTime.now()`; never `Thread.sleep` (use Awaitility for async results).
- One behavior per test, named for it: `rejectsExpiredToken()`. No order dependencies or shared mutable static state.

## Prove it

Break the code and confirm a test fails. Run one class with `./mvnw test -Dtest=ItemServiceTest`, then everything:

```sh
./mvnw verify
```
