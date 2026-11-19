---
name: kotlin-android-security
description: Secure this Kotlin app on the device - storage of tokens and personal data, network security, exported components and intents, WebViews, permissions, and secrets in the APK (OWASP MASVS). Use when handling credentials or personal data, adding a network call, component, deep link, WebView, or permission, or reviewing app changes for security.
---

# App security

Anything in the APK is public: it can be decompiled, and its storage read on rooted devices. The server is the security boundary.

## Rules

1. **No secrets in the app.** API secrets, signing keys, and admin credentials belong on a server; `BuildConfig` fields, resources, and native libraries are all extractable.
2. **Tokens and personal data** are stored encrypted with a key in the Android Keystore (Tink or Jetpack Security), in app-private storage; never in plain SharedPreferences or DataStore, external storage, or logs.
3. **Network:** HTTPS only (no `usesCleartextTraffic`), the platform TrustManager, and certificate pinning only with a backup pin and a rotation plan; configure it in `network_security_config.xml`.
4. **Components:** `android:exported="false"` unless another app must reach it; exported ones need a signature permission and validate every Intent extra; use explicit Intents for your own components.
5. **Deep links** are untrusted input: validate parameters, never auto-run actions from them, and verify App Links (`autoVerify`).
6. **PendingIntents** are `FLAG_IMMUTABLE` with explicit Intents.
7. **WebView:** load only your own HTTPS content; JavaScript and `addJavascriptInterface` only for trusted pages; file and content access off; never `proceed()` on SSL errors.
8. **Files:** share through a `FileProvider` with temporary grants; never `MODE_WORLD_READABLE`.
9. **Permissions:** request the fewest, at the moment they are needed, and handle denial.
10. **Biometrics and auth:** `BiometricPrompt` bound to a Keystore key (`CryptoObject`) for sensitive actions; sign-in through Credential Manager or the server's OAuth flow with PKCE, never embedded passwords.
11. **Release builds:** R8 on, `debuggable` off, no debug menus or logs with personal data, and `allowBackup` or backup rules that exclude secrets.

## Review checklist

Search the diff for `exported="true"`, `putString(` with tokens, `Log.`, `BuildConfig.`, `addJavascriptInterface`, `cleartext`, `checkServerTrusted`, `PendingIntent.get`, `MODE_WORLD`, and new `<uses-permission>`.
