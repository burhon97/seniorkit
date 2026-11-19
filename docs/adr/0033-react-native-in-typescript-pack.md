# ADR-0033: React Native and Expo in the TypeScript pack; 80 rules and 21 skills per pack

- Status: accepted
- Date: 2026-11-19

## Context

A React Native or Expo app was detected as a React web app: it got `frontend-dev` and `frontend-reviewer` agents and browser rules (`dangerouslySetInnerHTML`, security headers, "return 400 on validation failure", secrets "read from env"). A bare app's committed `android/` and `ios/` folders also matched the Kotlin, Swift, and sometimes Java packs (Rainbow, Mattermost, Expensify), whose Android and Apple app rules do not describe a React Native host. Nothing covered the app's real risks: tokens in AsyncStorage, secrets bundled through `EXPO_PUBLIC_` or react-native-config, permissive WebViews, cleartext traffic.

## Decision

- **In the TypeScript pack, not a new pack.** React Native shares the language, `package.json`, the package managers, lint, typecheck, and Jest with the rest of the pack, and the verify steps work unchanged. Facets: `framework` (`react-native` from dependencies, devDependencies, or peerDependencies; `expo`), `native: committed` (`android/app/build.gradle*` or `ios/Podfile`; otherwise Expo's Continuous Native Generation), `navigation` (expo-router, react-navigation), `storage` (secure, async-storage, mmkv, sqlite), `state` (redux, zustand, tanstack-query), `build: eas`, and `test` (`@testing-library/react-native`, detox, maestro).
- **A mobile side.** React Native gets `mobile-dev` and `mobile-reviewer` (ADR 0024) and seven `typescript-rn-*` skills; the frontend side, its skills, and the browser-only rules are off for it. Shared rules that assume a server (validation returning 400, secrets from env, server-side error logs) are replaced for React Native by app versions.
- **Native hosts.** Kotlin, Swift, and Java skip a React Native app: `dependencies.react-native` in `package.json`, or the host markers (`@react-native/gradle-plugin`, `com.facebook.react.settings`, or `native_modules.gradle` in a `settings.gradle`; `use_react_native!` in a Podfile) for a monorepo root whose app is a package. Libraries list react-native as a peer and keep the native packs, since their Kotlin and Swift code is the product (react-native-mmkv, io-app's Expo modules).
- **Checks (11).** Tokens in AsyncStorage or MMKV without encryption, secrets in `EXPO_PUBLIC_` or `Config.`, WebViews with `originWhitelist={['*']}`, file access, or mixed content, cleartext API URLs (named hosts only, so localhost, 10.0.2.2, and LAN IPs pass), cleartext and debuggable Android manifests, Android backups, ATS turned off, secrets in `console.*`, and `Math.random()` tokens. Push device tokens are not credentials and are not reported (Artsy). A `ScrollView` plus `.map` check was dropped after tuning: in real apps it fired mostly on short tab bars and option rows, so lists stay a rule and a skill.
- **Limits.** The schema allows 80 rules (was 60) and 21 skills (was 14): skills stay at 7 per side, and the TypeScript pack now has three sides. As in ADR 0022, each project renders only the rules whose `when` matches, and the golden test still holds every generated file to its line budget.
- **`seniorkit run`** allows `adb` and `xcrun` for React Native apps, which no longer get them from the Kotlin and Swift packs.
- **Release gate.** SC33 requires the React Native fixtures (`expo-app-clean`, `react-native-app-vuln`) to pass SC1-SC4 and SC14 with at least 10 React Native issue types; the gate's prefix helpers accept a check-id prefix ending in `-` (`typescript.rn-`).

## Consequences

- Tuned on Rainbow, Mattermost, Bluesky, Expensify, Rocket.Chat, Artsy's Eigen, Italy's IO app, Zulip, Ignite's boilerplate, the obytes template, react-native-mmkv, and Expo's router example. The remaining findings are real: Mattermost and Rocket.Chat allow cleartext and turn off ATS for self-hosted servers, Rainbow's dApp browser and Eigen's reCAPTCHA WebView allow any origin, and Eigen's WebViews allow file access and mixed content.
- `expo-app-clean` was generated with `create-expo-app` (Expo SDK 58, React Native 0.88, TypeScript 6) and checked in Docker: lint, typecheck, and 5 tests pass. After `seniorkit init --git-hooks`, a clean commit goes through, and a type error or a failing test blocks it.
- TypeScript 6 no longer loads `@types/*` packages automatically, so the fixture's `tsconfig.json` lists `"types": ["jest"]`.
