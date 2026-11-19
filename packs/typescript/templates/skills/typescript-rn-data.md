---
name: typescript-rn-data
description: Fetch, cache, store, and sync data in this React Native app - a typed API client, {{if has "state" "tanstack-query"}}TanStack Query{{else}}cached server state{{end}}, offline behaviour, local storage{{if has "storage" "sqlite"}} and the local database{{end}}, and background work. Use when adding an API call, cache, local storage, offline support, sync, or a background task.
---

# Data and offline

## API client

1. **One typed client** (base URL, auth header, timeout, JSON parsing) used by every call; responses are validated with a schema{{if has "validation" "zod"}} (Zod){{end}} before the app trusts them.
2. **HTTPS only,** a timeout on every request, and `AbortController` to cancel requests when a screen unmounts.
3. **Auth:** the access token comes from secure storage; on 401 refresh once, then sign out. Never retry a non-idempotent request automatically.

## Server state

{{if has "state" "tanstack-query"}}- Read with `useQuery` (query keys per resource and parameters), write with `useMutation` and invalidate or update the affected queries; set `staleTime` deliberately.
- Wire `onlineManager` to NetInfo and `focusManager` to `AppState` so queries pause offline and refetch when the app returns.
{{- else}}- Keep server data in one cache layer (TanStack Query is the usual choice), not copied into component state; refetch when the app returns to the foreground.
{{- end}}
- Optimistic updates roll back on failure and show the error.

## Local storage

| Data | Store |
|---|---|
| Tokens, passwords, keys | expo-secure-store or react-native-keychain |
| Small preferences | {{if has "storage" "mmkv"}}MMKV{{else}}AsyncStorage{{end}} |
| Records, lists, offline queues | {{if has "storage" "sqlite"}}the project's database (migrations for every schema change){{else}}SQLite (expo-sqlite or op-sqlite), with migrations{{end}} |
| Files | `expo-file-system` / the app's document directory |

Version persisted data and migrate it; an app update must open data written by the previous version.

## Offline

1. Every screen shows cached data with its age, and a clear offline state; writes made offline go into a queue and sync when the network returns.
2. Sync is idempotent (client-generated IDs, retry-safe requests) and resolves conflicts the way the product decides, never silently.
3. Background work ({{if has "framework" "expo"}}expo-background-task / expo-task-manager{{else}}the platform's background fetch{{end}}) is short, may never run, and the app must not depend on it.

## Done when

The feature works offline and after coming back online, survives an app restart, and has tests for the client, cache keys, and migrations.
