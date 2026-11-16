# ADR-0016: Java pack

- Status: accepted
- Date: 2026-11-16

## Context

Java (mostly Spring Boot) is the largest backend stack SeniorKit does not cover. ADR-0002 promised that a new stack is a pack. Java manifests are XML (`pom.xml`) or a Groovy or Kotlin build script (`build.gradle`, `build.gradle.kts`), neither of which a static Go binary can evaluate, and the build tool is usually run through a committed wrapper (`./mvnw`, `./gradlew`).

## Decision

- **Data only, no manifest parser.** Dependencies are detected with `content_regex` on `**/pom.xml`, `**/build.gradle*`, and `gradle/libs.versions.toml` (group ids and artifact names), so multi-module builds are covered from the root. Build scripts are never run. A Gradle build counts as Java only when it applies a Java plugin or has Java sources, so a Kotlin-only build is not reported as Java.
- **Facets.** `build` (maven, gradle), `wrapper` (mvnw, gradlew, only in the package itself), `framework` (spring-boot, quarkus, micronaut), `web` (webflux), `orm` (jpa, jdbc, mybatis, jooq), `migrations` (flyway, liquibase), `database`, `auth` (spring-security, jwt), `validation`, `test` (junit, testcontainers), `lint` (checkstyle, spotbugs, pmd, errorprone), `format` (spotless), `deploy`.
- **One template helper.** `jvm "maven args" "gradle args"` renders the command for the detected tool, through the wrapper when it is committed. Gradle wins only when it is the sole build, or the only one with a wrapper.
- **Core learns Java data, not Java logic:** `**/*.java` joins the cross-stack source files, `System.getenv(` the environment reads, `pom.xml` and `build.gradle*` the package markers; a root Maven or Gradle build (including `settings.gradle*`) keeps its modules as one package. `seniorkit run` allows `java`, `mvn`, `./mvnw`, `gradle`, and `./gradlew` for Java packages. The hook runner resolves `./` commands against the package directory, which any pack can use.
- **Verify, no dependency audit hook.** The pre-commit hook runs Maven `verify` or Gradle `check`, which compile, test, and run the linters bound to the build. OWASP dependency-check needs a large NVD download, too slow for a commit hook, so the rules point to it for CI instead; `java.vulnerable-dependency` catches the best-known critical versions (Log4Shell, commons-collections, Text4Shell) offline.
- **Checks.** 22 pattern checks: SQL and JPQL concatenation, `Runtime.exec` and `sh -c`, Java and Jackson polymorphic deserialization, XXE, trust-all TLS, MD5/SHA-1, broken ciphers and ECB, `Random` for tokens, weak JWT keys, uploads stored under the client's name, open redirects, Spring Security `permitAll` and CSRF (skipped when the app is stateless), CORS `*`, Actuator `include=*`, stack traces in errors, a literal datasource password, known-critical dependency versions, empty catches, `printStackTrace`, and no linter or wrapper. Heuristics have a confidence below 1.

## Consequences

- The core gained no `if java` branches outside two existing per-language switches (`seniorkit run`'s allowed tools and the stack label names).
- Regex detection can be fooled by a dependency in a comment or a disabled profile, and misses versions set through properties (`${log4j.version}`) or a BOM. A real POM or Gradle model is left for later.
- `./mvnw` and `./gradlew` are POSIX scripts; on Windows the hook reports the command as missing rather than running `mvnw.cmd`.
- Kotlin sources are not checked; a Kotlin pack can reuse the same detection and helper.
