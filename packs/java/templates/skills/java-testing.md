---
name: java-testing
description: Write production-grade Java tests in this service with JUnit 5 - unit tests, framework slice tests, real-database integration tests, AssertJ, and Mockito only at boundaries. Use when adding or fixing tests for controllers, services, repositories, or jobs.
---

# Testing

Runner: {{if has "test" "junit"}}JUnit 5{{else}}none detected - ask the user to add JUnit 5 before writing tests; do not substitute another framework{{end}}. Put tests in `src/test/java` under the same package as the code, and reuse the existing base classes, fixtures, and builders.

## Layers

1. **Services:** plain unit tests with constructor-injected fakes or Mockito mocks for boundaries only (clock, external APIs, mail). Never mock the class under test or value objects.
2. **Endpoints:** {{if has "framework" "spring-boot"}}`@WebMvcTest(ItemController.class)` with `MockMvc`{{if has "web" "webflux"}} (`@WebFluxTest` with `WebTestClient` for reactive controllers){{end}} and `@MockitoBean` services{{else if has "framework" "quarkus"}}`@QuarkusTest` with REST Assured{{else if has "framework" "micronaut"}}`@MicronautTest` with the HTTP client{{else}}the framework's HTTP test support{{end}}; assert status, JSON body (`jsonPath`), and side effects.
3. **Database:** run repositories against the production engine{{if has "test" "testcontainers"}} with Testcontainers (`@Container` with `@ServiceConnection` or a shared container){{else}} (Testcontainers is the usual way){{end}}, not H2. Each test cleans up or runs in a rolled-back transaction.

## Cases every endpoint needs

Success with the exact response shape; each invalid field; unauthenticated (401); another user's resource (403/404); not found; conflict; and a downstream failure returning a generic 500.

## How

- AssertJ (`assertThat(...)`) for readable assertions; `assertThatThrownBy` for exceptions.
- `@ParameterizedTest` with `@CsvSource` or `@MethodSource` for input variations, with readable names.
- Inject a `Clock` instead of calling `LocalDateTime.now()`; never `Thread.sleep` (use Awaitility for async results).
- One behavior per test, named for it: `rejectsExpiredToken()`. No order dependencies or shared mutable static state.

## Prove it

Break the code and confirm a test fails. Run one class with `{{jvm "test -Dtest=ItemServiceTest" "test --tests ItemServiceTest"}}`, then everything:

```sh
{{jvm "verify" "check"}}
```
