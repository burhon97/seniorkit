# Schemas

JSON Schemas shared across components. Each schema is versioned in its filename (`*.v1.json`).
A breaking change means a new file, never an edit to a released one.

- `audit-report.v1.json` (S3-T11): written by `seniorkit audit --format json`, validated by the backend.
- `cli-output.v1.json` (S1-T12): the CLI's `--json` output, consumed by the plugin.
