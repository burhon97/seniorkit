# ADR-0032: GitHub Actions add-on pack

- Status: accepted
- Date: 2026-11-19

## Context

Workflows run with repository secrets and a token that can push code, in every project whatever its stack. The incidents of recent years follow a few patterns: script injection from issue and pull request text (`${{ github.event.issue.title }}` in a `run:`), "pwn requests" that check out a pull request's code in a `pull_request_target` job, moved tags of third-party actions (tj-actions/changed-files, 2025), and tokens with more rights than the job needs. SeniorKit only checked that a project had CI at all.

## Decision

- **An add-on pack, `gha`,** applying when `.github/workflows/` has a workflow. Facets: `lint` (actionlint, zizmor), `ci_updates` (dependabot with the `github-actions` ecosystem, renovate). There is no `ci` facet: every fixture with a workflow would have to list it, and no rule needs it.
- **Verify.** `actionlint` and `zizmor --offline --min-severity medium .github/workflows` when the project uses them; their own configuration decides the policy (zizmor's default also wants `actions/*` pinned, which SeniorKit's own check does not require).
- **Checks (9).**
  - Script injection is reported on a `run:`/`script:` line or a script line, never on a `key: ${{ ... }}` input or `env:` entry (the safe way to pass the text), and not for `toJSON(...)`, which yields a quoted JSON string (Electron, Next.js).
  - `pull_request_target` plus a checkout of `github.event.pull_request.head.*`, `github.head_ref`, or `refs/pull/N/merge` later in the file is critical; the line reported is the checkout's `ref:`, through the `at` group (ADR 0029).
  - Unpinned actions are third-party ones (any owner but `actions/` and `github/`) whose ref is not a 40-character SHA; the owner exclusion is built from a trie, as RE2 has no lookahead (ADR 0030). zizmor's `# zizmor: ignore[unpinned-uses]` comment is honored (Home Assistant). Same-organization actions on `@main` (PyTorch, Grafana) are still reported: a pattern cannot know the repository's owner, and a moving branch runs new code with the caller's secrets.
  - Missing `permissions`, self-hosted runners on pull requests, and missing action updates are low.
- **Monorepos.** Workflows live in the root `.github/` of every monorepo, so `.github/` does not make the root a workspace (ADR 0028); the regex checks run over the whole repository.
- **Pack order.** Packs load stack packs first and add-ons after (each group alphabetical), so `CLAUDE.md` leads with the language's rules.
- **Release gate.** SC32 requires the planted fixture to pass SC1-SC4 and SC14 and at least 8 GitHub Actions issue types; the pack applies to every stack, so it is not tied to a facet.

## Consequences

- Every generated `CLAUDE.md` for a project with workflows gains the five workflow rules and the `gha-workflows` skill; the fixtures' third-party actions are now pinned to commit SHAs resolved from their tags.
- The hook was tested end to end in Docker: a clean workflow passes, an actionlint syntax error blocks the commit, and an injected `${{ github.event.pull_request.title }}` is blocked by both actionlint and zizmor.
- SeniorKit's own workflows pin every action and declare permissions; they have no findings.
