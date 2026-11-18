---
name: dart-flutter-data
description: Handle networking, local storage, offline behavior, and background work in this Flutter app - repositories, {{if has "network" "dio"}}Dio{{else}}an HTTP client{{end}} with timeouts, {{if has "orm" "drift"}}Drift{{else}}local storage{{end}}, caching, and error states. Use when loading or saving data, calling an API, caching, syncing, or adding a model.
---

# Data and network

Find the existing API client, repositories, and storage and extend them; never add a second HTTP client or database.

## Network

1. **One client** ({{if has "network" "dio"}}a shared `Dio` with `BaseOptions(connectTimeout: ..., receiveTimeout: ...)` and an interceptor for auth and token refresh{{else}}a shared `http.Client` wrapped in an API class with timeouts (`.timeout(...)`){{end}}), HTTPS only.
2. **Typed models:** decode JSON into model classes ({{if has "codegen" "build_runner"}}json_serializable or freezed{{else}}`fromJson` factories{{end}}) and validate required fields; never pass `Map<String, dynamic>` to the UI.
3. **Errors are values:** repositories turn timeouts, offline, 4xx, and 5xx into typed failures the state layer can show, with a retry; 401 refreshes the token or signs out.
4. **Cancel** requests a screen no longer needs{{if has "network" "dio"}} (`CancelToken`){{end}}.

## Local storage

- {{if has "orm" "drift"}}Drift: tables and DAOs with typed queries, `watch()` streams for reactive lists, and a `MigrationStrategy` step for every schema version, tested with drift's migration tests.{{else if has "orm" "sqflite"}}sqflite: parameterized queries (`?` with `arguments`), transactions for related writes, and an `onUpgrade` migration for every version.{{else if has "orm" "isar"}}Isar: collections with indexes for the fields you query, and migrations when fields change.{{else if has "orm" "hive"}}Hive: typed boxes with registered adapters, and a migration when a type changes.{{else}}Use the existing store; every schema change has a migration, and user data survives upgrades.{{end}}
- Small settings in SharedPreferences; tokens in flutter_secure_storage only.

## Offline first

- Show cached data first, refresh in the background, and update through a stream.
- Queue writes made offline and replay them idempotently when the network returns.
- Heavy parsing (large JSON lists) runs in an isolate (`compute` or `Isolate.run`).

## Done when

The feature works offline, recovers when the network returns, handles slow and failing responses, and has repository tests with a fake API and an in-memory database.
