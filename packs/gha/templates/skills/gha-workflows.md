---
name: gha-workflows
description: Write and review GitHub Actions workflows and composite actions safely - least-privilege tokens, SHA-pinned actions, no script injection from event text, pull_request_target and workflow_run pitfalls, OIDC deploys, caching, timeouts, and concurrency. Use when adding or changing anything in .github/workflows or an action.yml, or reviewing it.
---

# GitHub Actions workflows

A workflow runs with the repository's secrets and a token that can push code. Treat every change to `.github/workflows/` like a change to production access.

## Template

```yaml
name: ci
on:
  pull_request:
  push:
    branches: [main]
permissions:
  contents: read
concurrency:
  group: ${{"{{"}} github.workflow {{"}}"}}-${{"{{"}} github.ref {{"}}"}}
  cancel-in-progress: true
jobs:
  test:
    runs-on: ubuntu-latest
    timeout-minutes: 15
    steps:
      - uses: actions/checkout@<40-char commit sha> # v5
        with:
          persist-credentials: false
      - uses: owner/setup-tool@<40-char commit sha> # v2.3.1
      - run: make test
```

## Rules

1. **Permissions:** `permissions: contents: read` at the top; add scopes on the single job that needs them (`pull-requests: write` to comment, `id-token: write` for OIDC). Never `write-all`.
2. **Pin actions to a commit SHA** with the version in a comment: always for third-party actions, and for `actions/*` and `github/*` too when the project pins them or runs zizmor. Keep them updated with Dependabot's `github-actions` ecosystem{{if has "ci_updates" "renovate"}} or Renovate{{end}}.
3. **No script injection:** never write `${{"{{"}} github.event.issue.title {{"}}"}}`, PR titles or bodies, comment bodies, commit messages, branch names (`github.head_ref`), or other user-controlled text inside `run:` or `script:`. Pass it through `env:` and use `"$VAR"`.
4. **Triggers:**
   - `pull_request` for building and testing PR code (no secrets for forks, read-only token).
   - `pull_request_target` and `workflow_run` run with secrets and a write token: never check out, build, or run the PR's code in them; only label, comment, or read artifacts as data.
   - `workflow_dispatch` inputs are user input too: validate them and pass them through `env:`.
5. **Secrets:** only in the jobs and steps that use them (step-level `env:`), never echoed or written to artifacts; cloud deploys use OIDC federation instead of stored keys; deploy jobs use a protected `environment:` with reviewers.
6. **Runners:** GitHub-hosted for pull requests; self-hosted only for trusted branches, ephemeral and isolated.
7. **Reliability:** `timeout-minutes` on every job, `concurrency` to cancel superseded runs, setup actions' `cache:` for dependencies, and pinned tool versions.
8. **Downloads:** no `curl ... | sh`; use a pinned action or verify a checksum.

## Before you finish

- [ ] {{if has "lint" "actionlint"}}`actionlint` passes{{else}}Run `actionlint` (syntax, expressions, shellcheck of `run:` blocks){{end}}{{if has "lint" "zizmor"}} and `zizmor .github/workflows` passes{{else}}, and `zizmor .github/workflows` for security issues{{end}}.
- [ ] New third-party actions are SHA-pinned; new jobs have least permissions and a timeout.
- [ ] No event text in `run:`; no PR code in `pull_request_target`.
