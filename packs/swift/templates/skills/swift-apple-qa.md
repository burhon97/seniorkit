---
name: swift-apple-qa
description: QA-test this Apple app on a simulator or device - build and install it, walk every user journey, and check states, input, rotation, backgrounding, offline behavior, permissions, dark mode, Dynamic Type, and VoiceOver. Use when QA-testing a screen, a feature, or the whole app before a release.
---

# App QA

## Build and run

```sh
xcodebuild -list                                   # find the scheme
xcodebuild build -scheme <App> -destination 'platform={{if has "platform" "ios"}}iOS Simulator,name=iPhone 16{{else}}macOS{{end}}' -derivedDataPath build
{{- if has "platform" "ios"}}
xcrun simctl boot "iPhone 16"; xcrun simctl install booted build/Build/Products/Debug-iphonesimulator/<App>.app
xcrun simctl launch --console booted <bundle id>
{{- end}}
```

Full Xcode is required; if only the command line tools are installed, run the package tests and report the journeys you could not test. Watch the console for crashes and runtime warnings (main thread checker, data races) while testing.

## Checklist for every screen and journey

1. **Renders:** no crash or blank screen; loading then content.
2. **Happy path:** the main task completes and the result is shown and saved.
3. **Input:** required fields, too-long text, emoji and right-to-left text, pasted text; errors are next to the field and keep the input.
4. **States:** loading, empty, error with retry, offline (Network Link Conditioner or airplane mode), slow network, and recovery.
5. **Lifecycle:** rotate{{if has "platform" "ios"}}, split view and Stage Manager on iPad{{end}}, background and return, and a relaunch after the system terminates the app: state and drafts survive.
6. **Navigation:** back gestures, deep links opened from outside ({{if has "platform" "ios"}}`xcrun simctl openurl booted <url>`{{else}}`open <url>`{{end}}), and push notifications that open a screen.
7. **Permissions:** deny, allow once, and change later in Settings; the app explains and recovers.
8. **Appearance:** dark mode, the largest Dynamic Type size, Increase Contrast, Reduce Motion, small and large devices.
9. **Accessibility:** VoiceOver reaches and names every control in a sensible order.
10. **Resilience:** double taps submit once; nothing sensitive in the console or the app switcher snapshot.

## Evidence

For each bug, record the device or simulator and OS version, the exact steps, what you saw, the console lines, and a screenshot ({{if has "platform" "ios"}}`xcrun simctl io booted screenshot bug.png`{{else}}`screencapture bug.png`{{end}}).
