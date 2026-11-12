# ADR-0004: Enforcement through `seniorkit hook` and generated `.claude/` files

- Status: accepted
- Date: 2026-10-30

## Context

Rules in CLAUDE.md are advice; the model can ignore them. SeniorKit's promise is that the
worst mistakes (committed secrets, commits with failing checks, known-vulnerable dependencies)
are blocked, not just discouraged. Claude Code exposes PreToolUse hooks: a command gets the tool
call as JSON on stdin and blocks it by exiting 2. Codex has no equivalent, but git has a
pre-commit hook. The generated agents and skills must also stay current without destroying edits.

## Decision

- **One binary, thin hooks.** `.claude/settings.json` gets three PreToolUse hooks that call
  `seniorkit hook secret-scan | pre-commit | dep-audit`. All logic lives in the versioned CLI;
  no shell scripts are generated. The hooks need `seniorkit` on PATH; `seniorkit doctor` checks it.
- **Failure policy (OQ7).** Block (exit 2, reason on stderr for Claude) on a detected secret, a
  staged local env file, a failing or timed-out verify command, and high or critical
  vulnerabilities. Warn and allow when the hook cannot do its job: malformed input, not a git
  repository, a missing tool, a command that exits 127, an audit that errors, or a panic.
  A broken hook must never wedge the user's session.
- **Commands come from the binary, not the repo.** Verify commands and audits are declared in
  `pack.yaml` (`verify`, `dep_audit`) and resolved at hook time from the embedded packs plus
  the facets in `.seniorkit/state.json`. A cloned repository cannot make the hook run an
  arbitrary program; the worst it can do is pick a different pack command. Commands run without
  a shell, with `CI=true`, in their own process group, inside one time budget (default 5 min).
- **Secret scanning.** One rule set (`cli/internal/secrets`) for hooks and, later, `audit`:
  provider formats plus name-based heuristics with entropy and placeholder filters. Findings are
  always redacted. For a commit, only added lines are scanned, plus the files a `git add` in the
  same command line will stage. Local env files are never scanned (that is where secrets belong)
  but staging one blocks the commit. Suppressions: an inline `seniorkit:allow-secret` or an entry
  with a required `reason` in `.seniorkit/secrets-allow.yaml`.
- **settings.json is merged as JSON.** Key order and every user entry are preserved; SeniorKit's
  hooks are recognized by the `seniorkit hook ` command prefix and replaced in place. Invalid JSON
  aborts the whole run before anything is written. Hooks the user removed stay removed (tracked
  in the state file, like deleted blocks).
- **Agents are core, skills are pack data.** Agents are senior/staff core templates filled with
  the selected rules. Packs declare the sides they provide (`roles`: frontend, backend), and each
  detected side gets a `<side>-dev` and a `<side>-reviewer`; `security-reviewer`, `test-writer`,
  and `qa-engineer` (tests the running app, never edits code) cover the whole project, so a
  project gets at most seven. A project with no detected side gets
  `developer` and `code-reviewer`. Packs contribute each role's senior skill set (at most fourteen
  per pack, 80 lines each); every skill names its role and the agent kinds that use it; agents load skills on demand and take rules and commands from CLAUDE.md, which subagents already load.
  (*Amended 2026-11-12: was three fixed agents and two skills per pack.*)
- **Whole-file ownership.** Agent and skill files cannot hold markers before their frontmatter,
  so SeniorKit records each file's content hash in the state file. Unedited files are updated or,
  when no longer selected, deleted; edited or foreign files are kept and reported; deleted files
  stay deleted. `--reset-block FILE` overwrites one.
- **Git hook for other agents (OQ8).** `--git-hooks` installs `.git/hooks/pre-commit` that runs
  `seniorkit hook git-pre-commit`. It never overwrites a hook it did not write and refuses when
  `core.hooksPath` is set (husky and similar), telling the user what line to add. A missing
  `seniorkit` makes it warn and allow, so a fresh clone can still commit.
- **Pinned formats (OQ13).** Generated files are validated in tests against JSON Schemas pinned
  to Claude Code 2.1.314 (`cli/testdata/claude-code/`), and the plugin against
  `claude plugin validate --strict`.

## Consequences

- Enforcement depends on the user's PATH; `doctor` reports it and the plugin runs `doctor` after
  init.
- `pre-commit` can take minutes on large test suites; the hook timeout in settings.json (600 s)
  is above the internal budget so SeniorKit, not Claude Code, reports the timeout.
- The command-line tokenizer that recognizes `git commit` is conservative, not a shell parser:
  it may run checks for a command that only mentions a commit, and scans everything when a
  `git add` path is quoted.
- `dep-audit` uses the user's package manager, which sends the dependency list (not code) to its
  registry, as running `npm audit` by hand would.
