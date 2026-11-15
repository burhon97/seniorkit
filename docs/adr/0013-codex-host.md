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
- `seniorkit run` still drives Claude Code only and refuses a Codex-only project with a clear
  message. Codex runs need `codex exec --json`, sandbox settings for worktrees and the network,
  and usage read from Codex's session logs; that is the next step.
- Command wording is converted mechanically; a command that relies on a Claude Code-only tool
  needs a sentence in the Codex note rather than a fork of the command.
