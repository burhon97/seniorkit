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

<!-- seniorkit:begin id=stack hash=7fd6bf04b8da -->
## Stack

- Spring Boot service in Kotlin with Spring Data JPA on PostgreSQL; Spring Security.
<!-- seniorkit:end id=stack -->

<!-- seniorkit:begin id=commands hash=7c33f3b82108 -->
## Commands

- Build, test, and lint: `./gradlew check`
- One test class: `./gradlew test --tests '*NoteServiceTest'`
- Before calling a task done, run the build command above and fix every failure and warning it reports.
<!-- seniorkit:end id=commands -->

<!-- seniorkit:begin id=architecture hash=8a091a0fe2ae -->
## Architecture

- Model absence with nullable types and handle it (`?.`, `?:`, early return); never use `!!` to silence the compiler, and keep `lateinit` for framework-injected fields only.
- Prefer `val`, read-only collections, and `data class` for values; model closed sets of states and results with `sealed` types and exhaustive `when`.
- Use structured concurrency: launch in a lifecycle scope, never `GlobalScope`; mark blocking I/O with `withContext(Dispatchers.IO)`; never block inside a coroutine or use `runBlocking` outside `main` and tests.
- Keep controllers thin: map request DTOs, call a service, return response DTOs; inject dependencies through the primary constructor and never return JPA entities from controllers.
- JPA entities are regular classes (not `data class`), with the kotlin-jpa and kotlin-spring plugins; write transactions on service methods with `@Transactional`.
- Ask before adding a dependency; declare it in the version catalog (`gradle/libs.versions.toml`) when the project has one, and prefer the libraries already used.
- Follow the Kotlin coding conventions and the existing package layout; one public class per file, named like the file.
<!-- seniorkit:end id=architecture -->

<!-- seniorkit:begin id=security hash=2fd0e4d88c03 -->
## Security

- Validate every request at the boundary (`@Valid` DTOs with Jakarta constraints) and reject unknown or oversized input.
- Never build SQL with string templates or `+`; bind parameters (`:name` in JPQL).
- Deny by default in the SecurityFilterChain (`anyRequest` authenticated) and check that the caller may act on the specific record (`@PreAuthorize` or an ownership check in the service).
- Never hardcode secrets, keys, or passwords; read them from the environment or a secret store.
- Never use MD5, SHA-1, DES, ECB, or kotlin.random for security; use SecureRandom, AES-GCM, and a password hasher, and never turn off TLS verification.
- Return generic error bodies from one handler (`@RestControllerAdvice` with ProblemDetail); never send exception messages or stack traces to clients.
<!-- seniorkit:end id=security -->

<!-- seniorkit:begin id=testing hash=617bd2d53b97 -->
## Testing

- Add or update tests for every behavior change: `@WebMvcTest` or `@SpringBootTest` with MockMvc for HTTP, plain unit tests for services, Testcontainers for the database.
- Prefer fakes for your own interfaces and MockK only at the boundaries; never mock the class under test or data classes.
- Test the failure paths too: invalid input, missing permissions, network and database errors, and empty states.
<!-- seniorkit:end id=testing -->
