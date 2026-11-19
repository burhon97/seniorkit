# ADR-0024: Kotlin pack and the mobile role

- Status: accepted
- Date: 2026-11-17

## Context

Kotlin covers three very different projects: Spring Boot and Ktor services, Android apps, and Kotlin Multiplatform apps that share code between Android, iOS, desktop, and a server. Android is a mobile app, which fits neither the frontend nor the backend role. The Java pack also matched Kotlin Spring Boot builds (they apply the Spring Boot plugin and a `java { toolchain }` block), so a Kotlin service would have received Java rules and two copies of the build in the hook.

## Decision

- **A `mobile` role.** `roles` accepts `mobile` next to `frontend` and `backend` (in that order); a project with a mobile side gets `mobile-dev` and `mobile-reviewer` agents, focused on screens and navigation, offline data, platform APIs and permissions, performance and battery, accessibility, and on-device security. Skills declare `role: mobile`. The order lives in one list, `pack.Roles`.
- **Detection.** `packs/kotlin` applies to a build that applies the Kotlin plugin, directly or through `alias(libs.plugins.kotlin...)`, to a `kotlin-maven-plugin`, or to Kotlin sources. Plugins and libraries are read as text from every build file and from `gradle/libs.versions.toml`, since modern builds declare them in the version catalog. `framework` is spring-boot, ktor (only with `ktor-server` artifacts, so an Android app's Ktor client is not a backend), android, or kmp; `ui` is compose or views; plus `orm` (jpa, exposed, room, sqldelight), `di` (hilt, koin), `test`, `lint` (detekt, ktlint), `format` (spotless), and the Java pack's `build` and `wrapper` facets, so the `jvm` template function picks Gradle or Maven and the wrapper.
- **Roles.** Backend for Spring Boot and Ktor; mobile for Android, or Multiplatform with Compose. The KotlinConf app (Compose Multiplatform plus a Ktor server) gets both.
- **Java pack narrowed.** It applies to a `pom.xml`, Java sources, or the `java`/`java-library` Gradle plugin by name, no longer to the Spring Boot, Quarkus, or Micronaut plugins or `java { }` alone; its build step skips when the Kotlin pack runs the same build.
- **Verify.** `./gradlew check` (or `mvn verify`); Android builds run `testDebugUnitTest lintDebug` instead, because `check` lints and tests every variant, plus `detekt` and `spotlessCheck` when applied.
- **Skills (14).** Seven backend (endpoints, database, coroutines, errors and observability, testing, security, QA) and seven mobile (architecture with unidirectional data flow, data and background work, performance, accessibility, testing, security per OWASP MASVS, QA on an emulator), at the 14-skill limit.
- **Checks (29), tuned on real projects** (Now in Android, Sunflower, Architecture Samples, KotlinConf, Ktor samples, a Spring Boot starter). Build logic (`build-logic/`, `buildSrc/`) and test-support modules (`core/testing`, `shared-test`) are left out of the code-quality checks; `runBlocking` matches calls, not imports. The remaining findings were real: `TopicUiState.Error -> TODO()` in Now in Android crashes on the error state, and the KotlinConf backend allows any CORS origin.
- **Core learns Kotlin data:** `**/*.kt` and `**/*.kts` join the cross-stack source files; `FooTest.kt` and the `androidTest`, `commonTest`, `jvmTest`, and `testFixtures` source sets count as tests; `.gradle/` and `.kotlin/` are skipped; `seniorkit run` allows the JVM build tools (and `adb` for Android) whatever the other languages are.

## Consequences

- The Spring Boot and Ktor hooks were tested end to end in Docker on the official starters (clean code passes; a compile error and a failing test block the commit). The Android hook commands were not run: the Android SDK's build tools do not run on Linux ARM containers, and no SDK was installed on the test machine.
- Gradle subprojects are not workspaces: a repository is one package whose facets are the union of its modules, so a backend module and an Android module share one CLAUDE.md.
- A Maven Kotlin project with a `pom.xml` still matches the Java pack too.
