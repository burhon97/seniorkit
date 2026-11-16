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

<!-- seniorkit:begin id=stack hash=c881388694e9 -->
## Stack

- Spring Boot service: controllers, services, and repositories per domain package; configuration in `application.yml` or `application.properties`.
- Database access: JPA (Hibernate) on PostgreSQL.
- Change the schema only with a new Flyway migration in `db/migration`; never edit an applied one or let Hibernate change the schema.
- Build: Maven. Add dependencies to the build file with an explicit version or the platform BOM; never copy jars into the repository.
<!-- seniorkit:end id=stack -->

<!-- seniorkit:begin id=commands hash=f873e7fc5a91 -->
## Commands

- Build and test: `./mvnw verify`; one test class: `./mvnw test -Dtest=ClassName`
- Run locally: `./mvnw spring-boot:run`
- Vulnerabilities: OWASP dependency-check (`./mvnw org.owasp:dependency-check-maven:check`) in CI.
- Before calling a task done, run the build and test command above and fix every compiler warning you introduced and every failure.
<!-- seniorkit:end id=commands -->

<!-- seniorkit:begin id=architecture hash=29a5e75f6d6e -->
## Architecture

- Keep controllers thin: validate input, call a service, map the result to a response DTO. Business logic lives in services; database access in repositories.
- Never return JPA entities from controllers or bind request bodies to them; use records as request and response DTOs.
- Use constructor injection with `final` fields; never field injection (`@Autowired` on a field) or static access to beans.
- Put `@Transactional` on service methods that write, never on controllers; no remote calls inside a transaction.
- Never swallow exceptions or catch `Exception`/`Throwable` without rethrowing; throw domain exceptions and map them to HTTP responses in one `@ControllerAdvice` or exception mapper.
- Return `Optional` instead of `null` from lookups; prefer immutable records and `List.copyOf` over mutable shared state.
- Read configuration through typed properties (`@ConfigurationProperties` or `@ConfigMapping`) with placeholders for the environment; add every new variable to `.env.example`.
- Log with SLF4J placeholders (`log.info("saved {}", id)`), never `System.out` or `printStackTrace`; never log secrets, tokens, passwords, or full request bodies.
- Prefer the JDK and the framework's starters; ask before adding a dependency.
<!-- seniorkit:end id=architecture -->

<!-- seniorkit:begin id=security hash=862d28a068f1 -->
## Security

- Never concatenate or `String.format` input into SQL or JPQL; use bind parameters (`?`, `:name`, `setParameter`) or derived repository queries.
- Validate every request body and parameter with Bean Validation (`@Valid` on the parameter, constraints like `@NotBlank` and `@Size` on the DTO).
- Deny by default: end the security rules with `.anyRequest().authenticated()` and check resource ownership in the service (`@PreAuthorize` or an explicit check), not only the role.
- Hash passwords with a password encoder (`BCryptPasswordEncoder` or `Argon2PasswordEncoder`); generate tokens with `SecureRandom`, never `Random`.
- Never deserialize untrusted data with `ObjectInputStream` or Jackson default typing; parse XML with DTDs and external entities disabled.
- Never pass input to `Runtime.exec` or `sh -c`; use `ProcessBuilder` with an argument list and an allowlist.
- Set connect and read timeouts on every outbound HTTP client, and never disable certificate or host name verification.
- Never hardcode secrets or passwords in code or `application*` files; use `${ENV_VAR}` placeholders.
- Expose only `health` and `info` Actuator endpoints publicly; never `include=*` or error responses with stack traces.
- Verify JWTs with a pinned algorithm and a key from configuration, and validate expiry, issuer, and audience.
- Resolve user-supplied file names against a base directory with `normalize()` and reject any path that does not `startsWith` it; never store uploads under the client's file name.
<!-- seniorkit:end id=security -->

<!-- seniorkit:begin id=testing hash=b0da2ec53b45 -->
## Testing

- Write JUnit 5 tests for every behavior change, including invalid-input and unauthorized cases; name them for the behavior.
- Test controllers with `@WebMvcTest` and `MockMvc`, repositories with `@DataJpaTest`; use `@SpringBootTest` only for end-to-end flows.
- Test database code against the real engine with Testcontainers, not H2 or mocks of repositories.
- Use AssertJ assertions and Mockito only at boundaries (external APIs, clock); never mock the class under test.
<!-- seniorkit:end id=testing -->
