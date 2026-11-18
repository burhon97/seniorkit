---
name: dart-flutter-data
description: Handle networking, local storage, offline behavior, and background work in this Flutter app - repositories, Dio with timeouts, local storage, caching, and error states. Use when loading or saving data, calling an API, caching, syncing, or adding a model.
---

# Data and network

Find the existing API client, repositories, and storage and extend them; never add a second HTTP client or database.

## Network

1. **One client** (a shared `Dio` with `BaseOptions(connectTimeout: ..., receiveTimeout: ...)` and an interceptor for auth and token refresh), HTTPS only.
2. **Typed models:** decode JSON into model classes (`fromJson` factories) and validate required fields; never pass `Map<String, dynamic>` to the UI.
3. **Errors are values:** repositories turn timeouts, offline, 4xx, and 5xx into typed failures the state layer can show, with a retry; 401 refreshes the token or signs out.
4. **Cancel** requests a screen no longer needs (`CancelToken`).

## Local storage

- Use the existing store; every schema change has a migration, and user data survives upgrades.
- Small settings in SharedPreferences; tokens in flutter_secure_storage only.

## Offline first

- Show cached data first, refresh in the background, and update through a stream.
- Queue writes made offline and replay them idempotently when the network returns.
- Heavy parsing (large JSON lists) runs in an isolate (`compute` or `Isolate.run`).

## Done when

The feature works offline, recovers when the network returns, handles slow and failing responses, and has repository tests with a fake API and an in-memory database.
