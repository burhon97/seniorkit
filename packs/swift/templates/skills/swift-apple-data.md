---
name: swift-apple-data
description: Handle local data, networking, offline behavior, and background work in this Apple app - {{if has "orm" "swiftdata"}}SwiftData{{else if has "orm" "coredata"}}Core Data{{else}}local storage{{end}}, async URLSession clients, caching, and background tasks. Use when loading or saving data, calling an API, caching, syncing, or scheduling background work.
---

# Data, network, and background work

Find the existing API client, persistence layer, and models and extend them; never add a second networking stack or database.

## Network

1. **One client** built on `URLSession` with `async` methods (`try await session.data(for: request)`), a base URL, auth added in one place, and timeouts (`timeoutIntervalForRequest`).
2. **Decode into DTOs** with `Codable` and map them to app models; never pass DTOs to views. Handle every status code: 401 refreshes or signs out, 5xx and offline show an error state with retry.
3. **Cancellation:** requests started for a screen run in its `.task` and stop when it goes away; check `Task.isCancelled` in long loops.
4. **HTTPS only** with the system's certificate evaluation; no ATS exceptions.

## Local data

- {{if has "orm" "swiftdata"}}SwiftData: `@Model` classes, one `ModelContainer` for the app, `@Query` in views for simple lists and a `ModelActor` for background imports; plan schema changes with a `VersionedSchema` and a `SchemaMigrationPlan`.{{else if has "orm" "coredata"}}Core Data: one `NSPersistentContainer`, `viewContext` for the UI only, background contexts (`performBackgroundTask`) for imports, and lightweight migrations for every model change.{{else}}Use the existing store; every schema change has a migration, and user data is never wiped on upgrade.{{end}}
- Small settings in `UserDefaults`; tokens and passwords in the Keychain only; caches in `Caches/`, user documents in `Application Support` with Data Protection.

## Offline and sync

- Show cached data first and refresh it; queue writes made offline and replay them idempotently when the network returns (`NWPathMonitor`).
- Background refresh and uploads go through `BGTaskScheduler` or background `URLSession` configurations, which survive the app being suspended.

## Done when

The feature works offline, recovers when the network returns, handles slow and failing responses, and has tests with a fake client (or `URLProtocol` stub) and an in-memory store.
