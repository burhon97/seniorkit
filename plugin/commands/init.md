---
description: Detect this project's stack and set up CLAUDE.md, AGENTS.md, subagents, skills, and enforcement hooks with SeniorKit
argument-hint: "[--git-hooks]"
allowed-tools: Bash(seniorkit version:*), Bash(seniorkit doctor:*), Bash(seniorkit init --json --dry-run:*)
---

Set up SeniorKit in this project. Follow these steps in order. Never edit the generated files yourself; the CLI writes them.

1. **Check the CLI.** Run `seniorkit version --min-version 0.1.0`.
   - Command not found: stop and tell the user to install it with `brew install burhon97/tap/seniorkit` or `go install github.com/burhon97/senior-kit/cli/cmd/seniorkit@latest`. Do not install it yourself.
   - Non-zero exit: show its message (it says how to upgrade) and stop.
2. **Preview.** Run `seniorkit init --json --dry-run $ARGUMENTS`. The JSON follows `schemas/cli-output.v1.json`.
3. **Summarize** for the user, briefly:
   - the detected stack (`packs` and the main `facets`), and for a monorepo each entry of `workspaces` (its `dir` and `packs`);
   - each entry of `files` whose `status` is not `unchanged`: its path and status, and for CLAUDE.md and AGENTS.md which sections (`blocks`) change;
   - every entry of `conflicts` (hand edits that will be kept) and every `skipped` file with its `reason`;
   - that the hooks in `.claude/settings.json` will block writes and commits containing secrets, and commits whose lint, typecheck, or tests fail.
   Offer to show the full diff (each file's `diff` field). If nothing would change, say so and stop.
4. **Ask** whether to apply these changes, then stop and wait for the answer. Do not continue in the same turn.
5. **Apply** only after the user clearly agrees: run `seniorkit init --yes $ARGUMENTS` and report the files it wrote. If they decline or are unsure, change nothing.
6. **Verify.** Run `seniorkit doctor` and report each failed or warning check with its fix. A failed `on-path` check means the hooks cannot run until `seniorkit` is on PATH.
