---
name: swift-apple-security
description: Secure this Apple app on the device - Keychain storage, App Transport Security, certificate trust, URL schemes and universal links, web views, privacy, and secrets in the bundle (OWASP MASVS). Use when handling credentials or personal data, adding a network call, deep link, web view, entitlement, or permission, or reviewing app changes for security.
---

# App security

Anything in the app bundle is public: it can be extracted from a device or an IPA. The server is the security boundary.

## Rules

1. **No secrets in the app.** API secrets, signing keys, and admin credentials live on a server; Info.plist values, xcconfig files, and constants in code are all extractable.
2. **Keychain** for tokens and passwords, with `kSecAttrAccessibleWhenUnlockedThisDeviceOnly` (or `AfterFirstUnlockThisDeviceOnly` for background use) and an access group only when an extension needs it; never UserDefaults, `@AppStorage`, plist files, or logs.
3. **Files** with personal data use Data Protection (`.completeFileProtection` or the project's class) and are excluded from backups when they are caches.
4. **Network:** ATS stays on; server trust is evaluated by the system (pin only with a backup pin and a rotation plan); no `NSAllowsArbitraryLoads`.
5. **Deep links** (URL schemes, universal links, `onOpenURL`) are untrusted input: parse strictly, never perform state-changing actions without the user's confirmation, and prefer universal links with an apple-app-site-association file.
6. **Web views:** WKWebView only, your own HTTPS content, no file access, and script message handlers that validate every message; never UIWebView.
7. **Authentication:** Sign in with Apple, passkeys, or the server's OAuth flow with `ASWebAuthenticationSession` and PKCE; biometrics through `LocalAuthentication` with a Keychain item protected by `SecAccessControl` (`.biometryCurrentSet`), not a boolean check.
8. **Privacy:** request permissions when needed with clear usage strings; declare collected data and required-reason APIs in `PrivacyInfo.xcprivacy`; redact sensitive screens from the app switcher snapshot if required.
9. **Logs:** os.Logger with `privacy: .private` for personal data; no `print` or `NSLog` of tokens.
10. **Release builds:** no debug menus, test endpoints, or verbose logging; entitlements limited to what the app uses.

## Review checklist

Search the diff for `UserDefaults` and `@AppStorage` with tokens, `kSecAttrAccessibleAlways`, `NSAllowsArbitraryLoads`, `.useCredential`, `UIWebView`, `onOpenURL`, `print(`, `NSLog(`, and new entitlements or usage descriptions.
