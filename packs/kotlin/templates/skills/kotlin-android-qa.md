---
name: kotlin-android-qa
description: QA-test this Kotlin app on an emulator or device - install it, walk every user journey, and check states, input, rotation, process death, offline behavior, permissions, dark mode, font scaling, and TalkBack. Use when QA-testing a screen, a feature, or the whole app before a release.
---

# App QA

## Build and install

```sh
{{jvm "-B verify" "installDebug"}}
adb shell monkey -p "$APP_ID" -c android.intent.category.LAUNCHER 1
```

Find `APP_ID` (the `applicationId`) in the app module's build file. Use a running emulator or device (`adb devices`); if none is available, run the unit and Compose tests, and report the journeys you could not test. Watch `adb logcat` for crashes (`AndroidRuntime`) and `StrictMode` violations while testing.

## Checklist for every screen and journey

1. **Renders:** no crash, no blank screen, loading then content.
2. **Happy path:** the main task completes and the result is shown and saved.
3. **Input:** required fields, too-long text, emoji and right-to-left text, pasted text; errors are next to the field and keep the input.
4. **States:** loading, empty, error with retry, offline (airplane mode), slow network (emulator network throttling), and recovery when the network returns.
5. **Lifecycle:** rotate, split screen, background and return, and process death (`adb shell am kill $APP_ID` while in the background, then reopen): state and input survive.
6. **Navigation:** system back and predictive back, deep links opened from outside, and the up button.
7. **Permissions:** deny, deny permanently, and grant later from settings; the app explains and recovers.
8. **Appearance:** dark mode, largest font size and display size, a small phone and a tablet.
9. **Accessibility:** TalkBack reaches and names every control in a sensible order; touch targets are large enough.
10. **Resilience:** double taps submit once; nothing sensitive in logcat, screenshots of sensitive screens are blocked if required.

## Evidence

For each bug, record the device and Android version, the exact steps, what you saw, the logcat lines, and a screenshot (`adb exec-out screencap -p > bug.png`).
