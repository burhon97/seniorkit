# SeniorKit plugin for Claude Code

A thin layer over the `seniorkit` CLI: every command runs the CLI with `--json --dry-run`, summarizes the
planned changes, asks you, and only then runs it with `--yes`. Writing still needs your normal Claude Code
permission for `seniorkit … --yes`, so nothing changes without two confirmations.

## Install

1. Install the CLI: `brew install burhon97/tap/seniorkit` or
   `go install github.com/burhon97/senior-kit/cli/cmd/seniorkit@latest`.
2. Install the plugin:

   ```text
   /plugin install seniorkit --marketplace burhon97/senior-kit
   ```

   From a local clone instead: `/plugin marketplace add ./` in the repository root, then
   `/plugin install seniorkit@seniorkit`.

## Commands

| Command | What it does |
|---|---|
| `/seniorkit:init [--git-hooks]` | Detect the stack and generate CLAUDE.md, AGENTS.md, `.claude/` agents and skills, and enforcement hooks. |
| `/seniorkit:update` | Show what changed in the stack and refresh the generated config. |
| `/seniorkit:audit [--fail-under N]` | Score security, AI setup, and quality, then fix the top findings one at a time. |
| `/seniorkit:doctor` | Check the CLI, config, hooks, and tools. |

The `seniorkit-conventions` skill teaches Claude to put your own rules outside the managed blocks, so
`update` never conflicts with them.

Manual test script: [TESTING.md](TESTING.md).
