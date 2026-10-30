# ADR-0005: Deterministic audit engine with a fixture benchmark

- Status: accepted
- Date: 2026-10-30

## Context

`seniorkit audit` must be trustworthy: a tool that cries wolf gets uninstalled, and one that misses
a planted SQL injection is worse than none. It must run offline, in seconds, with no LLM, and its
report must be safe to upload because it can never contain code.

## Decision

- **One check type, two sources.** A check is metadata (stable id, category, severity, confidence,
  title, fix) plus `Applies` and `Run` functions. Built-in checks (AI setup, cross-stack security,
  quality, and Go AST checks) live in `audit/checks`; stack pattern checks are declared in
  `pack.yaml` with one of five detectors (`regex`, `absent_regex`, `absent_file`,
  `json_path_missing`, `manifest_dep`), so a stack's checks need no Go code.
- **Go gets an AST, TypeScript gets patterns.** Go files are parsed once per audit with `go/parser`
  (no cgo, no type checking) and shared through `Input.Memo`. TypeScript checks are RE2 patterns
  with file-level `unless` exclusions; heuristic ones have confidence below 1 and severity at most
  medium (see docs/scoring.md). Full TS analysis stays out of the MVP.
- **Determinism.** Checks run in parallel (GOMAXPROCS workers) and results are sorted by severity,
  check id, file, and line, so output never depends on scheduling. Cancellation stops the run.
  A check that errors is listed in `errors` and the rest of the audit stands.
- **Score.** Per category, 100 minus severity weight × confidence per finding, capped at twice the
  weight per check; overall is 50% security, 25% AI setup, 25% quality. Experimental and suppressed
  findings do not count.
- **Suppressions need a reason.** `.seniorkit/audit-ignore.yaml` (check, optional path glob,
  required reason, optional expiry) or an inline `seniorkit-ignore <id>: <reason>`. An entry
  without a reason fails the audit; an expired one stops working and becomes a finding.
- **Report = upload allowlist.** `schemas/audit-report.v1.json` rejects unknown fields, absolute
  and `..` paths, and oversized values. Findings carry fixed messages, never source lines or secret
  values (not even redacted prefixes, unlike the hook messages a user sees locally).
- **The benchmark is the gate.** Every `*-vuln` fixture lists its planted issues in
  `EXPECTED.yaml`; the benchmark requires exactly those findings (100% recall and precision on the
  fixtures), no medium-or-higher finding on any clean fixture after `init`, a clean score of at
  least 90, at least 15 issue types, and fixture coverage for every registered check.
  `docs/checks.md` is generated from the registry and checked for drift.

## Consequences

- Adding a check means planting it in a vulnerable fixture and keeping the clean fixtures clean;
  the benchmark fails otherwise.
- Pattern checks miss what spans files (an unvalidated body passed to another module) and can be
  silenced by a validator anywhere in the same file. Their confidence reflects that.
- The fixtures are small; real-world precision is unproven until dogfooding (S6-T10).
