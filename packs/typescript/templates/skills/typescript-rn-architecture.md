---
name: typescript-rn-architecture
description: Design and build screens, navigation, and state in this {{if has "framework" "expo"}}Expo{{else}}React Native{{end}} app the way a senior engineer would - thin screens, hooks and services, {{if has "navigation" "expo-router"}}Expo Router{{else if has "navigation" "react-navigation"}}React Navigation{{else}}typed navigation{{end}}, feature folders, and platform differences in one place. Use when creating or refactoring a screen, component, hook, route, native module, or feature.
---

# App architecture

{{if has "framework" "expo"}}Expo{{else}}React Native{{end}} app{{if has "navigation" "expo-router"}}; routes are files in `app/` (Expo Router){{else if has "navigation" "react-navigation"}}; navigation with React Navigation{{end}}{{if has "state" "redux"}}; app state in Redux Toolkit{{else if has "state" "zustand"}}; app state in Zustand{{end}}{{if has "state" "tanstack-query"}}; server data in TanStack Query{{end}}. Before writing, find the closest existing feature and mirror its folders, naming, and components.

## Layers

- **Screens** read route params, call hooks, and render components. No `fetch`, storage, or business rules in a screen.
- **Hooks and services** own data and logic: {{if has "state" "tanstack-query"}}`useQuery`/`useMutation` hooks around a typed API client{{else}}a typed API client called from hooks{{end}}, storage behind small modules, and pure functions for rules, so they can be tested without rendering.
- **Components** are presentational: props in, callbacks out, styled with `StyleSheet.create` or the project's styling library; no inline objects re-created on every render in hot paths.
- **Feature folders** (`src/features/notes/{api,hooks,components}`); shared UI and theme in one common folder.{{if has "navigation" "expo-router"}} Files in `app/` stay thin and import the feature's screen.{{end}}

## Rules

1. **Typed navigation:** {{if has "navigation" "expo-router"}}typed routes (`href` objects, `useLocalSearchParams<...>()`), validated before use; guards in a layout redirect signed-out users.{{else}}a `ParamList` type per navigator and `useNavigation`/`useRoute` typed with it; auth decides which stack is mounted, not a check inside each screen.{{end}}
2. **One state per screen** with loading, empty, error, and data; model it with a discriminated union and handle every case.
3. **Platform differences** in `.ios.tsx` / `.android.tsx` files or one `Platform.select`, never `Platform.OS` checks scattered through the UI.
4. **Safe areas and keyboard:** `SafeAreaView`/`useSafeAreaInsets` from react-native-safe-area-context and `KeyboardAvoidingView` (or the project's keyboard library) on every form.
5. **Effects clean up:** subscriptions, timers, listeners (`AppState`, `Linking`, `Keyboard`), and in-flight requests (`AbortController`) are cancelled on unmount.
6. **Native code:** {{if has "framework" "expo"}}new native behaviour goes into an Expo module or config plugin{{else}}new native behaviour goes into a Turbo Module with a typed spec{{end}}; keep its API small, typed, and validated on both sides.
{{- if and (has "framework" "expo") (not (has "native" "committed"))}}
7. **Continuous Native Generation:** never hand-edit `android/` or `ios/`; change `app.json` / `app.config.*` and config plugins, then `npx expo prebuild --clean`.
{{- end}}

## Done when

The screen handles loading, empty, error, and data, works on Android and iOS with the keyboard open, survives backgrounding, and has tests for its hooks and a component test. Then run the lint, typecheck, and test commands from CLAUDE.md.
