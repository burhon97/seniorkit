---
name: dart-flutter-qa
description: QA-test this Flutter app on a device, emulator, or Chrome - run it, walk every user journey, and check states, input, rotation, backgrounding, offline behavior, permissions, dark mode, text scaling, and screen readers. Use when QA-testing a screen, a feature, or the whole app before a release.
---

# App QA

## Run it

```sh
flutter devices
flutter run -d <device>{{if has "platform" "web"}}            # or -d chrome{{end}}
```

Use a running emulator, a device, {{if has "platform" "web"}}or Chrome {{end}}(`flutter devices`); if none is available, run `flutter test` and report the journeys you could not test. Watch the console for exceptions, `RenderFlex overflowed` errors, and `setState() called after dispose()`.

## Checklist for every screen and journey

1. **Renders:** no red error screen, no overflow stripes, no blank screen; loading then content.
2. **Happy path:** the main task completes and the result is shown and saved.
3. **Input:** required fields, too-long text, emoji and right-to-left text, pasted text; errors are next to the field and keep the input.
4. **States:** loading, empty, error with retry, offline (airplane mode), slow network, and recovery.
5. **Lifecycle:** rotate, background and return, and a restart; state and drafts survive where they should.
6. **Navigation:** back button and back gesture, deep links opened from outside{{if has "platform" "android"}} (`adb shell am start -a android.intent.action.VIEW -d <url>`){{end}}, and notifications that open a screen.
7. **Permissions:** deny, deny permanently, and grant later in Settings; the app explains and recovers.
8. **Appearance:** dark mode, 200% text scale, small and large screens{{if has "platform" "web"}}, and narrow and wide browser windows{{end}}.
9. **Accessibility:** TalkBack and VoiceOver reach and name every control in a sensible order.
10. **Resilience:** double taps submit once; nothing sensitive in the console.

## Evidence

For each bug, record the device and OS version, the exact steps, what you saw, the console output, and a screenshot (`flutter screenshot`).
