# SeniorKit in CI

`seniorkit audit` runs in any CI. It needs no network, no account, and no backend: it reads the checkout and writes a report. This page covers the output formats, the gates, and how to adopt SeniorKit on a codebase that already has findings.

## Outputs

| Flag | Output | For |
|---|---|---|
| `--format text` (default) | Scores, the fixes to make first, every finding | The job log |
| `--format json` | [`audit-report.v1`](../schemas/audit-report.v1.json) | Scripts and dashboards |
| `--format sarif` | SARIF 2.1.0 | GitHub code scanning and other SARIF viewers |
| `--format markdown` | Scores, counts, the top 5 fixes, and up to 20 new findings | `$GITHUB_STEP_SUMMARY` or a pull request comment |

`-o FILE` writes the report to a file instead of stdout. Like the JSON report, SARIF and markdown carry file paths, line numbers, and fixed messages only, never code: no `snippet` or `contextRegion`.

In SARIF, each check is a rule with its fix as the help text. Severity maps to the SARIF level (critical and high are `error`, medium is `warning`, low is `note`), and security checks carry a `security-severity` score so code scanning ranks them. A finding about a whole package, such as a missing `CLAUDE.md`, has no line of its own. It is shown on line 1 of the package's `CLAUDE.md`, `AGENTS.md`, manifest, or README, whichever exists, and its message says what it applies to. Suppressed findings are included as suppressed results with your reason, so code scanning shows them as dismissed.

## Gates

Both gates exit with code 4, so a CI step fails. With either gate set, a check that failed to run (its error is in the report) exits 1 instead: its findings are missing, so the score cannot be trusted.

- `--fail-under N` fails when the overall score is below N.
- `--fail-on-new SEVERITY` fails when a finding at or above that severity (`critical`, `high`, `medium`, or `low`) is new. Without a baseline every finding counts as new, so this is a plain "no medium or worse" gate. Experimental checks never fail it.

## Baselines: adopt without fixing everything first

An existing codebase usually starts with findings. A baseline records them as accepted, so CI fails only on findings a change introduces:

```sh
seniorkit audit --write-baseline .seniorkit/baseline.json
git add .seniorkit/baseline.json
```

Then in CI:

```sh
seniorkit audit --baseline .seniorkit/baseline.json --fail-on-new medium
```

Findings in the baseline show as "(in baseline)" in text output and as `"baselineState": "unchanged"` in JSON and SARIF. The summary line counts new, existing, and fixed findings.

Each finding is matched by a fingerprint: a hash of the check id, the file, and the flagged line's text with whitespace collapsed. Line numbers are not part of it, so inserting or removing code above a finding keeps it in the baseline. Editing the flagged line, or moving it to another file, makes it new. Reformatting that changes only whitespace does not.

- The baseline holds check ids and fingerprints, never paths or code. It is safe to commit.
- To accept the current state again, for example after a large refactor, rerun `--write-baseline` and review the diff.
- A baseline with unknown fields or another `schemaVersion` is rejected rather than read as empty, so a broken file can't silently accept everything.
- Fingerprints stay on your machine and in your CI.
- A suppression (`.seniorkit/audit-ignore.yaml` or an inline `seniorkit-ignore`) is for a finding you have decided is acceptable, with a reason. A baseline entry is for one you will fix later.

## GitHub Actions

A SeniorKit Action that installs and verifies a signed release is planned (S7-T4). Until it ships, install a tagged release with `go install` (both need a published release; see [releasing.md](releasing.md)):

```yaml
jobs:
  seniorkit:
    runs-on: ubuntu-latest
    permissions:
      contents: read
      security-events: write # only for the SARIF upload
    steps:
      - uses: actions/checkout@<sha> # pin actions by commit SHA
      - uses: actions/setup-go@<sha>
        with: { go-version: stable }
      - run: go install github.com/burhon97/seniorkit/cli/cmd/seniorkit@<version>
      - run: seniorkit audit --format sarif -o seniorkit.sarif
      - run: seniorkit audit --format markdown >> "$GITHUB_STEP_SUMMARY"
      - uses: github/codeql-action/upload-sarif@<sha>
        if: always()
        with: { sarif_file: seniorkit.sarif, category: seniorkit }
      - run: seniorkit audit --baseline .seniorkit/baseline.json --fail-on-new medium
```

Uploading SARIF to code scanning needs a public repository or GitHub Advanced Security. Without either, drop the upload step: the job summary and the exit code work everywhere.

## Cursor

Cursor reads `AGENTS.md` from the project root as project rules, so `seniorkit init` covers Cursor users without a separate file. `seniorkit audit` reports a leftover `.cursorrules` file (`ai.legacy-cursorrules`, low), a format Cursor has deprecated, so its rules can move to `AGENTS.md` or `.cursor/rules/`. SeniorKit's Claude Code hooks do not run in Cursor; `seniorkit init --git-hooks` gives Cursor users the same pre-commit checks.
