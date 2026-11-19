---
name: dart-flutter-security
description: Secure this Flutter app on the device - secure storage, TLS, secrets in the binary, deep links, WebViews, platform channels, and the Android and iOS host settings (OWASP MASVS). Use when handling credentials or personal data, adding a network call, deep link, WebView, plugin, or permission, or reviewing app changes for security.
---

# App security

Anything in the app is public: Dart code, assets, and `--dart-define` values can be extracted from the APK, IPA, or web bundle. The server is the security boundary.

## Rules

1. **No secrets in the app.** API secrets and signing keys live on a server; `--dart-define`, `.env` assets, and constants are all readable.
2. **Secure storage:** tokens and passwords in flutter_secure_storage (Keychain on iOS, Keystore-backed on Android); never SharedPreferences, Hive, plain files, or logs. Clear them on sign-out.
3. **Network:** HTTPS only; never set `badCertificateCallback` to accept everything; certificate pinning only with a backup pin and a rotation plan.
4. **Host settings:** Android `usesCleartextTraffic` off and components `exported="false"` unless needed; iOS App Transport Security on; release builds obfuscated (`--obfuscate --split-debug-info`).
5. **Deep links** and push payloads are untrusted input: parse and validate them, route through the router's redirect logic, and never perform state-changing actions without confirmation.
6. **WebViews:** load only your own HTTPS pages; JavaScript channels only for them, with origin checks and payload validation; block navigation to other hosts.
7. **Platform channels:** validate arguments on both sides; native code is as exposed as Dart code.
8. **Permissions:** request them when needed with a clear reason, and handle denial and permanent denial.
9. **Authentication:** OAuth with PKCE through the system browser (flutter_appauth or the platform's web auth session), never an embedded WebView login; biometrics through local_auth guarding a secure-storage key, not a boolean.
10. **Logs and screenshots:** no tokens or personal data in `print`/`debugPrint`; protect sensitive screens from screenshots if required.

## Review checklist

Search the diff for `setString(` with tokens, `badCertificateCallback`, `http://`, `print(`, `--dart-define` secrets, `addJavaScriptChannel`, `usesCleartextTraffic`, `NSAllowsArbitraryLoads`, and new permissions or plugins.
