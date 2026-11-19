---
name: kotlin-testing
description: Write Kotlin tests for this {{if has "framework" "ktor"}}Ktor{{else}}Spring Boot{{end}} service that pin behavior - fast unit tests, HTTP tests, and database tests on the real engine, covering validation, authorization, and failure paths. Use when adding or fixing tests.
---

# Testing

Frameworks: {{facet "test"}}. Put tests next to the existing ones under `src/test/kotlin` and reuse their helpers and fixtures.

## Layers

1. **Unit** tests for services and domain logic with fakes for their ports; {{if has "test" "mockk"}}MockK (`coEvery`, `coVerify`) only at boundaries{{else}}hand-written fakes{{end}}, never the class under test.
2. **HTTP** tests {{if has "framework" "spring-boot"}}with `@WebMvcTest(NoteController::class)` and the MockMvc Kotlin DSL for controllers, or `@SpringBootTest` + `@AutoConfigureMockMvc` for the full stack{{else}}with `testApplication { application { module() }; client.post(...) }` and a JSON-configured client{{end}}; assert status, body, and headers.
3. **Database** tests against the real engine{{if has "test" "testcontainers"}} with Testcontainers (`@ServiceConnection` in Spring Boot){{end}}; never mock the ORM, and start each test from a known state.
4. **Coroutines** with `runTest` from kotlinx-coroutines-test; inject dispatchers so tests control time.

## Cases every endpoint needs

- Success with the exact response shape.
- Each invalid field (400 with the field), unauthenticated (401), forbidden or another user's record (403/404), not found, conflict.
- A downstream failure (generic 500, logged) and a timeout.

## How

- One behavior per test, named in backticks (`` fun `rejects a blank title`() ``).
- {{if has "test" "kotest"}}Kotest specs and data-driven `withData` for validation tables{{else}}`@ParameterizedTest` with `@MethodSource` for validation tables{{end}}.
- Build data with small factory functions with defaults (`aNote(title = "x")`), not shared mutable fixtures.
- No `Thread.sleep`; control the clock with an injected `Clock`.

## Prove it

Break the code (remove an authorization check, drop a constraint) and confirm a test fails, then restore it. Run:
```sh
{{jvm "-B verify" "check"}}
```
