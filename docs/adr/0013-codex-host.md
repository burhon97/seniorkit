# 0013: Set up the AI tool SeniorKit runs in (Claude Code or Codex)

- Status: accepted
- Date: 2026-11-15

## Context

SeniorKit generated AGENTS.md for every agent, but its agents, skills, hooks, and commands were
Claude Code only. Codex now has the same building blocks under other names: custom agents in
`.codex/agents/*.toml` (name, description, developer_instructions), skills in `.agents/skills/`
(the same SKILL.md format), hooks in `.codex/hooks.json` (the same layout as Claude Code's
settings, run once the user trusts them), and user skills in `~/.agents/skills` invoked as
`$name`. Users should not have to know which files their tool needs.

## Decision

- **Detect the host.** `seniorkit` walks its parent processes for the nearest `claude` or `codex`
  (native binaries, the npm packages run by Node, or the desktop apps), then falls back to the
  variables each sets in its shell (`CLAUDECODE`, `CODEX_*`). `--agent` and `$SENIORKIT_AGENT`
  override it.
- **Hosts accumulate.** The project's hosts are recorded in `.seniorkit/state.json`. Running in
  a new tool adds it; nothing is removed unless `--agent` says so. Older state files mean Claude
  Code. From a plain terminal: the project's hosts, else its `.claude/`/`.codex/` folders, else the
  installed tools, else Claude Code.
- **One source, two renderings.** Agent templates take a host (rules file, command prefix, skill
  folder, how to load a skill); for Codex the rendered agent becomes TOML. The Codex hooks reuse
  the settings merge, and the hook parser maps Codex's `apply_patch` and shell tools onto the
  same checks. CLAUDE.md is generated only for Claude Code; AGENTS.md always.
- **Commands as Codex skills.** `plugin/commands/*.md` stays the single source; a copy is
  embedded in the CLI (kept current by a test) and turned into `seniorkit-<name>` skills with a
  short note mapping Claude Code's tools to Codex's. `seniorkit setup` installs them in
  `~/.agents/skills`, replacing only files that carry SeniorKit's marker. It runs from a terminal,
  because Codex's sandbox blocks writes outside the project.

## Consequences

- Codex agents cannot be limited to some tools; reviewers are told not to edit files instead.
- `seniorkit run` drives either tool through one `Agent` interface (see "Parallel runs in
  Codex" below); task selection, machine limits, merging, and checkpoints are shared.
- Command wording is converted mechanically; a command that relies on a Claude Code-only tool
  needs a sentence in the Codex note rather than a fork of the command.

## Parallel runs in Codex

- **Sessions.** `codex exec --json --sandbox workspace-write` with approvals off, the network
  on (package installs), and `--add-dir` for the repository's git folder (a worktree commits
  there) and the package and build caches. Options go before `resume <thread id>`, so a resumed
  session keeps them. The prompt is `$seniorkit-build T-n`, the skill `seniorkit setup`
  installs; a run refuses to start without it.
- **Events.** `thread.started` gives the id to resume, `item.completed` agent messages the
  result (and a `NEEDS-DECISION:` line), `turn.completed` the tokens (uncached input plus
  output), `turn.failed`/`error` a failure, a usage limit when its message says so.
- **Usage.** Codex does not put rate limits in exec's output. They are read from the session's
  log, `$CODEX_HOME/sessions/**/rollout-*-<thread>.jsonl`: the last `rate_limits` object
  (`used_percent` 0-100, `window_minutes`, `resets_at`), found wherever it is nested because the
  line layout has changed between versions. Windows are told apart by length, not by
  primary/secondary. The probe is one read-only "Reply with OK." session. While a task runs its
  log is read every 30 seconds.
- **Plan.** `chatgpt_plan_type` from the claims of the id token in `$CODEX_HOME/auth.json` (not
  verified, never sent) maps to codex-plus, codex-pro, codex-business, or codex-enterprise, with
  their own cost history; `--plan` sets it when unknown.
- **Secrets.** Codex skips project hooks the user has not trusted, so every finished task, from
  either tool, is scanned for secrets and local env files before it lands; a hit keeps it on its
  branch.
- **Sandbox of the caller.** Started from Codex, `seniorkit run` itself needs to run outside
  Codex's sandbox (it starts Codex sessions and keeps worktrees in the user cache); the
  `$seniorkit-run` skill asks the user to approve that, or gives them the terminal command.
- The event and log formats come from the Codex source (exec_events.rs, protocol.rs), not from a
  live session yet; the parser ignores unknown lines, and an unreported usage falls back to at
  most two tasks at once.
