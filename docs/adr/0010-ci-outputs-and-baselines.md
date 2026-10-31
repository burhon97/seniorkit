# ADR-0010: CI outputs, fingerprints, and baselines

- Status: accepted
- Date: 2026-10-31

## Context

`audit --fail-under` worked in CI, but a single score is a blunt gate (Sprint 7). Teams need findings where reviewers look (code scanning), and a way to adopt SeniorKit on a codebase that already has findings without fixing all of them first. Both need a finding to keep its identity from one run to the next. The privacy promise still holds: reports carry no code.

## Decision

- **SARIF 2.1.0** (`--format sarif`): one run, one rule per check that ran (title as the short description, fix as the help, a `precision` from the confidence). Severity maps to `level` (critical and high are `error`, medium is `warning`, low is `note`). Security rules carry `security-severity` (9.5, 8.0, 5.5, 3.0), which GitHub buckets back to the same severity. Results carry a relative URI under `%SRCROOT%`, a start line, and the fixed message. There is no `snippet`, `contextRegion`, or `originalUriBaseIds`, so no code and no absolute path. Check errors become tool execution notifications.
- **Anchors.** Code scanning needs a file for every alert, but some findings are about a whole package (a missing `CLAUDE.md`). Those are shown on line 1 of the package's `CLAUDE.md` or `AGENTS.md` (AI-setup checks only), then its `package.json`, `go.mod`, or `README.md`, then the same files at the root, whichever exists first. The result is marked `projectLevel` and its message says what it applies to. A finding with a file but no line goes on line 1 of that file.
- **Suppressions** are emitted as suppressed results: `external` for `.seniorkit/audit-ignore.yaml`, `inSource` for an inline `seniorkit-ignore` comment, with the reason as the justification. The plan said `external` for both; `inSource` is the accurate SARIF kind for a comment.
- **Fingerprints**: the first 128 bits of SHA-256 over the check id, the file, the flagged line with whitespace collapsed, and how many earlier findings share those three. Line numbers are left out, so moving code keeps the fingerprint, while editing the flagged line changes it. Findings without a line hash an empty text. Fingerprints go into the JSON report (`fingerprint`, optional) and SARIF `partialFingerprints` under `seniorkit/v1`. Changing the algorithm means a new key and baseline version.
- **Fingerprints stay local.** A hash of a short, guessable line (`secret = "changeme"`) can be confirmed by guessing. The upload payload therefore drops `fingerprint` and `baselineState`, although the schema allows both so a newer CLI never breaks an older backend.
- **Baselines** (`--write-baseline`, `--baseline`): a JSON file with `schemaVersion: 1` and sorted `{checkId, fingerprint}` pairs. It has no paths, code, or timestamps, so it diffs cleanly when committed. Entries match as a multiset. Unknown fields, another version, a malformed entry, or a file over 4 MiB are errors, so a broken baseline never accepts every finding. Applying one sets `baselineState` (`new` or `unchanged`, the SARIF names) and counts fixed entries. The score ignores the baseline: it reports the code as it is.
- **`--fail-on-new SEVERITY`** exits 4 (the gate code, shared with `--fail-under`) when a scored finding at or above the severity is not in the baseline. Without a baseline every finding is new. Experimental checks never fail it.
- **Markdown** (`--format markdown`) has a fixed size: scores, counts, the top 5 fixes, and at most 20 new findings. Repository text in it (file names, which whoever opens a pull request chooses) is escaped so it cannot inject links, images, HTML, or table cells.

## Consequences

- SC14 (schema validation on every fixture) and SC15 (baseline round trip, moved lines, a planted issue) run in `make verify-mvp` and in the unit tests. The official schema is vendored in `cli/internal/audit/testdata/`.
- Whitespace-only reformatting keeps fingerprints. Real edits to a flagged line make the finding new, and the fix is to review it and rerun `--write-baseline`.
- Two identical flagged lines in one file are told apart by their order, so deleting the first one makes the second match the first's fingerprint. The total count stays right.
- Whether GitHub shows anchored results on the expected file is checked by hand once (SC14), with the repository public or with GitHub Advanced Security (OQ16).
