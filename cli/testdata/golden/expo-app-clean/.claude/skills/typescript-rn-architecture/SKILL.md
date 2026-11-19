---
name: typescript-rn-architecture
description: Design and build screens, navigation, and state in this Expo app the way a senior engineer would - thin screens, hooks and services, Expo Router, feature folders, and platform differences in one place. Use when creating or refactoring a screen, component, hook, route, native module, or feature.
---

# App architecture

Expo app; routes are files in `app/` (Expo Router); server data in TanStack Query. Before writing, find the closest existing feature and mirror its folders, naming, and components.

## Layers

- **Screens** read route params, call hooks, and render components. No `fetch`, storage, or business rules in a screen.
- **Hooks and services** own data and logic: `useQuery`/`useMutation` hooks around a typed API client, storage behind small modules, and pure functions for rules, so they can be tested without rendering.
- **Components** are presentational: props in, callbacks out, styled with `StyleSheet.create` or the project's styling library; no inline objects re-created on every render in hot paths.
- **Feature folders** (`src/features/notes/{api,hooks,components}`); shared UI and theme in one common folder. Files in `app/` stay thin and import the feature's screen.

## Rules

1. **Typed navigation:** typed routes (`href` objects, `useLocalSearchParams<...>()`), validated before use; guards in a layout redirect signed-out users.
2. **One state per screen** with loading, empty, error, and data; model it with a discriminated union and handle every case.
3. **Platform differences** in `.ios.tsx` / `.android.tsx` files or one `Platform.select`, never `Platform.OS` checks scattered through the UI.
4. **Safe areas and keyboard:** `SafeAreaView`/`useSafeAreaInsets` from react-native-safe-area-context and `KeyboardAvoidingView` (or the project's keyboard library) on every form.
5. **Effects clean up:** subscriptions, timers, listeners (`AppState`, `Linking`, `Keyboard`), and in-flight requests (`AbortController`) are cancelled on unmount.
6. **Native code:** new native behaviour goes into an Expo module or config plugin; keep its API small, typed, and validated on both sides.
7. **Continuous Native Generation:** never hand-edit `android/` or `ios/`; change `app.json` / `app.config.*` and config plugins, then `npx expo prebuild --clean`.

## Done when

The screen handles loading, empty, error, and data, works on Android and iOS with the keyboard open, survives backgrounding, and has tests for its hooks and a component test. Then run the lint, typecheck, and test commands from CLAUDE.md.
