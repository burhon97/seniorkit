---
name: kotlin-android-data
description: Handle local storage, networking, offline sync, and background work in this Kotlin app - repositories as the single source of truth, {{if has "orm" "room"}}Room{{else}}local storage{{end}}, cancellable network calls, and WorkManager. Use when loading or saving data, calling an API, caching, or scheduling background work.
---

# Data, network, and background work

Find the existing repositories, data sources, and network client and extend them; never add a second HTTP client or database.

## Repositories

1. **Offline first.** The UI reads from local storage ({{if has "orm" "room"}}Room DAOs returning `Flow`{{else if has "orm" "sqldelight"}}SQLDelight queries as `Flow`{{else}}DataStore or the local database{{end}}); the repository refreshes it from the network and the UI updates through the flow.
2. **Main-safe.** Repository and data source functions are `suspend` or return `Flow` and move blocking work with `withContext(ioDispatcher)` (an injected dispatcher, so tests control it).
3. **Errors are data.** Map network and database failures to a result or an error state; never let an exception reach the UI unhandled, and rethrow `CancellationException`.

## Network

- One shared client ({{if has "framework" "kmp"}}Ktor client with an engine per platform{{else}}Retrofit/OkHttp or Ktor client{{end}}) with connect and read timeouts, HTTPS only, and auth added by an interceptor or plugin.
- Parse responses into network DTOs and map them to domain models at the repository; never pass DTOs to the UI.
- Requests run in a scope tied to the caller and are cancelled with it; retries only for idempotent calls, with backoff.
- Paginate large lists ({{if has "orm" "room"}}Paging 3 with a `RemoteMediator`{{else}}cursor pages{{end}}).

## Local storage

- {{if has "orm" "room"}}Room: one `@Dao` per aggregate, `suspend` writes, `Flow` reads, transactions with `@Transaction`, and a migration (`Migration(3, 4)` or `@AutoMigration`) for every schema change, tested with `MigrationTestHelper`; never `fallbackToDestructiveMigration()` in release.{{else}}Every schema change has a migration; never wipe user data on upgrade.{{end}}
- Small key-value settings in DataStore, not SharedPreferences; secrets encrypted with a Keystore key.

## Background work

- Work that must finish (uploads, sync) goes through WorkManager with constraints (`NetworkType.CONNECTED`) and backoff; unique work names prevent duplicates.
- Never start long work from a ViewModel that outlives the screen; never use `GlobalScope`.

## Done when

The feature works offline (airplane mode), recovers when the network returns, handles slow and failing responses, and has repository tests with fakes for the network and an in-memory database.
