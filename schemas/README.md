# Schemas

JSON Schemas shared across components. Each schema is versioned in its filename (`*.v1.json`).
A breaking change means a new file, never an edit to a released one.

- `audit-report.v1.json` (S3-T11, **frozen**): written by `seniorkit audit --format json`. It is also
  the upload allowlist: the backend (S4) rejects any field it does not list, any absolute or `..`
  path, and anything over the size limits. It holds paths, lines, and fixed messages, never code.
- `cli-output.v1.json` (S1-T12): `seniorkit init|update --json`, consumed by the plugin.
- `doctor-output.v1.json` (S2-T11): `seniorkit doctor --json`.

Pack definitions use [`packs/schema/pack.schema.json`](../packs/schema/pack.schema.json).
