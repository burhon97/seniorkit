# ADR-0026: Dart pack and detect.unless

- Status: accepted
- Date: 2026-11-18

## Context

Dart covers Flutter apps and Dart servers (Dart Frog, Shelf, Serverpod). A Flutter app carries generated native hosts: `android/` (a Gradle build applying `kotlin-android`, with a `MainActivity.kt`), `ios/` and `macos/` (Xcode projects with an `AppDelegate.swift`), and `linux/` and `windows/` (CMake projects). Without help, the Kotlin, Swift, C, and C++ packs all applied to every Flutter app: native skills, a backend agent from the C++ pack, and a Kotlin hook step running `gradle` at the root, which fails. Immich's `android/` folder is also discovered as a workspace of its own, where no `pubspec.yaml` is visible.

## Decision

- **`detect.unless`.** A pack lists conditions that keep it off even when `applies` matches. It is evaluated in the same directory as `applies`, so it must recognize the host from inside the host folder too: Kotlin skips builds that apply Flutter's Gradle plugin or load scripts from the Flutter SDK (`dev.flutter.flutter-gradle-plugin`, `flutter-plugin-loader`, `flutter_tools/gradle/`); Swift skips `FlutterAppDelegate` and Flutter's Podfile hooks; C and C++ skip CMake files with `FLUTTER_MANAGED_DIR` or `flutter_assemble`. All of them also skip a directory whose `pubspec.yaml` uses the Flutter SDK. A monorepo's real Kotlin backend in its own folder keeps its pack.
- **Detection.** `pubspec.yaml` applies the pack; dependencies are read as YAML text from every `pubspec.yaml` (workspace members included). `framework` is flutter, dart_frog, shelf, or serverpod; `platform` comes from the host folders; plus `state`, `navigation`, `orm`, `network`, `storage` (flutter_secure_storage), `codegen` (build_runner, and `committed` when generated files are in the tree), `test`, `tests: root`, `lint`, and `workspace` (pub, melos).
- **Roles.** Mobile for Flutter (including web and desktop targets: the role's focus fits all of them), backend for the servers.
- **Verify.** `dart format --output=none --set-exit-if-changed .`, `dart run build_runner build` only when generated code is not committed, `flutter analyze` or `dart analyze`, and `flutter test` or `dart test` when the root has tests (a workspace root without tests leaves them to its packages).
- **Checks (19), tuned on real projects** (Immich, AppFlowy, LocalSend, the Flutter samples, Dart Frog's examples): SQL is reported only for a value interpolated after `=`, `<`, `>`, `LIKE`, `IN (`, or `VALUES (`, so Immich's `UPDATE $table SET ${assignments}` is not; cleartext URLs only in requests and client options, not `Uri.parse('http://$url')` built for the browser. The remaining findings were real: LocalSend accepts any certificate for its local instance check, and Immich allows cleartext HTTP and turns ATS off (a self-hosted app reaching user servers).
- **Core learns Dart data:** `**/*.dart` joins the cross-stack source files; `foo_test.dart` and `integration_test/` count as tests; `.dart_tool/` and `.fvm/` are skipped; `Platform.environment[` counts as an environment read; `seniorkit run` allows `dart` and `flutter`; `doctor` can install Flutter and the Dart SDK.

## Consequences

- The pre-commit commands were not run against a real Flutter project in this change: the test machine's Docker storage was full and read-only. Detection, checks, and fixtures were verified on the real repositories above.
- `unless` turns a pack off for the whole directory: a single package that holds a Flutter app and real Kotlin or Swift code outside the hosts gets only the Dart pack.
