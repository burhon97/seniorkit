---
name: typescript-rn-security
description: Secure this React Native app on the device - secrets in the bundle, secure storage, TLS, deep links, WebViews, native modules, permissions, and the Android and iOS settings (OWASP MASVS). Use when handling credentials or personal data, adding a network call, deep link, WebView, permission, or native module, or reviewing app changes for security.
---

# App security

Everything in the app is public: the JavaScript bundle, assets, {{if has "framework" "expo"}}`EXPO_PUBLIC_*` values, and `app.json` `extra`{{else}}react-native-config values, and constants{{end}} can be read from the APK or IPA. The server is the security boundary.

## Rules

1. **No secrets in the app.** API secrets, service keys, and signing keys live on a server; the app gets short-lived tokens for the signed-in user.
2. **Secure storage:** tokens and passwords in {{if has "storage" "secure"}}the project's secure storage (Keychain and Android Keystore){{else}}expo-secure-store or react-native-keychain{{end}}; never AsyncStorage, unencrypted MMKV, persisted Redux state, or logs. Clear them on sign-out.
3. **Network:** HTTPS only; no `usesCleartextTraffic` or `NSAllowsArbitraryLoads` in release; certificate pinning only with a backup pin and a rotation plan.
4. **Deep links and push payloads** are untrusted input: parse and validate params, route through the navigator's auth logic, and confirm before any state-changing action. Prefer verified App Links and Universal Links over custom schemes for sign-in callbacks.
5. **WebViews:** load only your own HTTPS origins (`originWhitelist`, `onShouldStartLoadWithRequest`); no `allowUniversalAccessFromFileURLs` or `mixedContentMode="always"`; check the origin and validate the payload of every `onMessage`, and never `injectJavaScript` with untrusted data.
6. **Authentication:** OAuth with PKCE in the system browser (expo-auth-session or react-native-app-auth), never a login form in a WebView; biometrics unlock a secure-storage key, not a boolean.
7. **Native modules** validate their arguments; they are as reachable as the JavaScript that calls them.
8. **Permissions:** ask when needed with a clear reason, and handle denial and permanent denial; declare only the permissions the app uses.
9. **Android release:** not debuggable, `allowBackup="false"` or backup rules that exclude tokens and databases, components `exported="false"` unless needed.
10. **Logs and crash reports:** no tokens or personal data in `console.*` or crash reporters; strip `console.*` from release builds.
{{- if has "build" "eas"}}
11. **EAS:** signing credentials stay in EAS; `eas.json` and `app.config.*` hold no secrets (use EAS environment variables marked secret, which still must not be `EXPO_PUBLIC_`).
{{- end}}

## Review checklist

Search the diff for `setItem(` with tokens, `EXPO_PUBLIC_` or `Config.` secrets, `http://`, `console.log(`, `originWhitelist`, `allowFileAccess`, `injectJavaScript`, `Linking.addEventListener`, `usesCleartextTraffic`, `NSAllowsArbitraryLoads`, `Math.random`, and new permissions or native dependencies.
