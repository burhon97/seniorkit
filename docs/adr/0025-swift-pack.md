# ADR-0025: Swift pack

- Status: accepted
- Date: 2026-11-17

## Context

Swift covers server code (Vapor, Hummingbird) built with SwiftPM and Apple apps built with Xcode, often with older Objective-C code alongside. App projects keep their structure in `project.pbxproj`, which is large, and building them needs Xcode, a scheme, and a simulator, none of which a commit hook can choose safely.

## Decision

- **One pack for Swift and Objective-C.** They share Xcode projects, and most Objective-C today lives inside Swift apps. `language` is swift and objc; Objective-C rules and checks apply only with objc.
- **Detection.** `Package.swift`, an `.xcodeproj` (root or one level down), XcodeGen, Tuist, or a Podfile. `framework` is vapor, hummingbird, or apple-app; `platform` (ios, macos, watchos, visionos) comes from SwiftPM platforms and `SDKROOT`/deployment targets; `ui` from `import SwiftUI/UIKit/AppKit`; `orm` (fluent, swiftdata, coredata, grdb); `test` (swift-testing, xctest, xcuitest); `lint`/`format` from their config files; `swift_mode: v6` from the tools version or `SWIFT_VERSION`.
- **App detection survives large projects.** Content searches read at most 64 KB per file and 500 files, and Wikipedia's 1.3 MB `project.pbxproj` and Kickstarter's 2,000 Swift files hid their app targets. Apps are also found by an app icon set, `AppDelegate.swift`/`SceneDelegate.swift`, an `@main ... : App` in a `*App.swift` file, `UIApplicationMain` in `main.m`, or launch keys in `Info.plist`.
- **Roles.** Backend for Vapor and Hummingbird; mobile for Apple apps (the role's focus on screens, platform APIs, permissions, and on-device security fits macOS apps too).
- **Verify.** SwiftLint (`--strict`), SwiftFormat or swift-format in lint mode, and `swift test` (or `swift build`) for packages without an Xcode project. App targets are not built by the hook: the commands rule names `xcodebuild test -scheme <App> -destination ...` and `xcodebuild -list`.
- **Checks (23), tuned on real projects** (Ice Cubes, NetNewsWire, Wikipedia iOS, Kickstarter iOS, the Vapor template). SQL is reported only for a plain `\(value)` or `\(unsafeRaw:)` in a value position (after `=`, `<`, `>`, `LIKE`, `IN (`, `VALUES (`), so NetNewsWire's column and table names (`SET \(name) = ?`, `\(Column.url)`, `FROM \(table)`) and SQLKit's `\(bind:)` are not; secrets in logs need the logged value to be the secret, not the word in a message; `UIWebView` in a comment is not use; `try!` on a literal regex is accepted; MD5 for cache keys is low severity. The remaining findings were real: NetNewsWire's ATS exception (an RSS reader that loads any feed) and `Thread.sleep` retries, and Kickstarter printing the push token.
- **Core learns Swift data:** `.swift`, `.m`, and `.mm` join the cross-stack source files; `FooTests.swift` and any `*Tests/` directory count as tests; `.build/`, `.swiftpm/`, `DerivedData/`, and `Pods/` are skipped; `Environment.get` and `ProcessInfo.processInfo.environment` count as environment reads; `seniorkit run` allows `swift`, `xcodebuild`, `xcrun`, SwiftLint, and SwiftFormat; `doctor` can install SwiftLint and SwiftFormat.

## Consequences

- The Vapor hook was tested end to end in the official Swift 6.4 Linux image (clean code passes; a compile error and a failing test block the commit). App builds were not run: they need full Xcode, which the test machine did not have.
- On macOS, Swift Testing's macros ship with Xcode, not with the command line tools: with only the command line tools, `swift test` fails to build any package that uses Swift Testing, so the hook blocks its commits the same way a manual `swift test` fails. Installing Xcode, or `xcode-select` pointing at it, fixes both.
- `@unchecked Sendable` and empty `catch {}` are reported at low severity and can be numerous in older apps; a comment with SAFETY next to an `@unchecked Sendable` silences that file.
- Local Swift packages inside an app (`Packages/*`) are part of the app's package, not workspaces of their own; their `swift test` is in the commands rule, not the hook.
