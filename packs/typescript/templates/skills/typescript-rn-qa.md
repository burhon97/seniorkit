---
name: typescript-rn-qa
description: QA-test this React Native app on an emulator, simulator, or device - run it, walk every user journey, and check states, input, keyboard, rotation, backgrounding, offline behaviour, deep links, permissions, dark mode, text scaling, and screen readers on Android and iOS. Use when QA-testing a screen, a feature, or the whole app before a release.
---

# App QA

## Run it

```sh
{{if has "framework" "expo"}}npx expo run:android      # or: npx expo run:ios (macOS)
# JS-only changes on an existing dev build: npx expo start{{else}}npx react-native run-android   # or: npx react-native run-ios (macOS)
npx react-native start         # Metro, if it is not already running{{end}}
```

Use a running emulator or simulator, or a device (`adb devices`, `xcrun simctl list devices booted`); if none is available, run the test suite and report the journeys you could not test. Watch Metro and the device logs (`adb logcat`, Xcode console) for red screens, yellow warnings, and unhandled promise rejections.

## Checklist for every screen and journey

1. **Renders:** no red screen, no blank screen, no content under the notch or home indicator; loading then content.
2. **Happy path:** the main task completes and the result is shown and saved.
3. **Input:** the keyboard never hides the focused field or the submit button; required fields, too-long text, emoji, pasted text; errors stay next to the field.
4. **States:** loading, empty, error with retry, offline (airplane mode), slow network, and recovery.
5. **Lifecycle:** rotate (if supported), background and return, and kill and reopen; state and drafts survive where they should.
6. **Navigation:** Android back button and iOS back swipe, deep links opened from outside (`npx uri-scheme open <url> --android` / `--ios`, or `adb shell am start -a android.intent.action.VIEW -d <url>`), and notifications that open a screen.
7. **Permissions:** deny, deny permanently, and grant later in Settings; the app explains and recovers.
8. **Appearance:** dark mode, the largest font size, small and large screens, both platforms.
9. **Accessibility:** TalkBack and VoiceOver reach and name every control in a sensible order.
10. **Resilience:** double taps submit once; nothing sensitive in the logs.

## Evidence

For each bug, record the platform, device and OS version, build type (debug or release), the exact steps, what you saw, the logs, and a screenshot (`adb exec-out screencap -p > shot.png`, `xcrun simctl io booted screenshot shot.png`).
