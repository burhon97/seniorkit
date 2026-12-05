# Audit scoring

`seniorkit audit` reports a score from 0 to 100 overall and for each category. The score is
deterministic: the same project always gets the same score.

## Findings

Every check has a stable id (see [checks.md](checks.md)), a category, a severity, and a confidence:

| Severity | Weight | Meaning |
|---|---|---|
| critical | 25 | Exploitable now, or a live credential |
| high | 10 | A likely vulnerability or a missing core safeguard |
| medium | 4 | A weakness that needs specific conditions, or a heuristic hit |
| low | 1 | Hygiene: missing docs, CI, or linting |

Confidence (0–1) is how sure the check is. Pattern checks that cannot see data flow, such as
"request data used without validation" (0.6), have lower confidence; a finding costs
`weight × confidence`. Heuristic checks are capped at medium severity. Secrets found in test files
are reported at low severity.

## Category score

Each category (security, AI setup, quality) starts at 100 and loses the cost of its findings.
One check can cost at most twice its severity weight, so a repeated issue does not hide every other
signal: twenty raw SQL queries cost the same as two. The floor is 0.

## Overall score

```
overall = 0.50 × security + 0.25 × AI setup + 0.25 × quality
```

rounded to the nearest integer. Security dominates because the cost of a breach dominates.

## What does not count

- **Experimental** checks are reported, marked as such, and excluded from every score. New checks
  start there until the fixture benchmark shows no false positives.
- **Suppressed** findings are listed in the report with their reason and excluded from the score.
  Suppress with an entry in `.seniorkit/audit-ignore.yaml`:

  ```yaml
  ignore:
    - check: go.sql-string-build
      path: "internal/legacy/**"   # optional glob; default: every file
      reason: legacy importer, inputs are generated internally
      expires: 2027-03-31          # optional; afterwards the finding returns
  ```

  or a comment on the line, or the line above: `// seniorkit-ignore go.shell-exec: admin-only tool`.
  A suppression without a reason is rejected. An expired one stops suppressing and is itself
  reported as `audit.expired-suppression`.

## Gating CI

`seniorkit audit --fail-under 80` exits 4 when the overall score is below 80, 1 when a check failed to run (its findings would be missing from the score), and 0 otherwise.
`--format json` writes the report in [`schemas/audit-report.v1.json`](../schemas/audit-report.v1.json).
