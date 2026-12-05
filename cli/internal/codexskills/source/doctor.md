---
description: Check that SeniorKit's CLI, config, hooks, and tools work in this project
allowed-tools: Bash(seniorkit config get audience:*), Bash(seniorkit version:*), Bash(seniorkit doctor:*)
---

Keep every message short and in plain words: lead with the result, explain technical terms in a few words, and skip anything the user does not need to decide or act.

**Audience.** Before your first question, run `seniorkit config get audience --json` and follow its `guidance` in every question, summary, and approval in these steps. Where a step below asks something the guidance says to decide yourself, decide it with a safe default and name the choice and why in one plain line instead of asking. The guidance never removes a question about money, data loss, anything that cannot be undone, or security. If the command fails, start in everyday words and match the user's level.

1. Run `seniorkit doctor --json --min-version 0.1.0`. If `seniorkit` is not found, tell the user to install it with `curl -fsSL https://burhon97.github.io/seniorkit/install.sh | sh` (macOS and Linux), `irm https://burhon97.github.io/seniorkit/install.ps1 | iex` (Windows PowerShell), or `go install github.com/burhon97/seniorkit/cli/cmd/seniorkit@latest`, and stop.
2. Report `healthy`, then each check whose `status` is `fail` or `warn`, with its `message` and `fix`. Group failures first. Keep passing checks to a one-line count.
3. Offer to run the fixes that are SeniorKit commands (for example `seniorkit update`). Run nothing else without asking.
4. **Missing tools.** For each check with an `install` command, ask the user once, in one question, which to install: list each tool with what it is for in a few words (for example "Maven: builds and tests this Java project") and its exact command. Install nothing they did not approve.
5. Run `seniorkit doctor --fix --yes --json --tool <approved tools, comma-separated>` and report each entry of `installs` (`installed` or `failed` with its `error`). If an install failed because it needs a password or a confirmation (for example a JDK installer), tell the user to run it themselves by typing `! seniorkit doctor --fix --tool <tool>` in the prompt. If a tool installed but still does not run, tell them to open a new terminal.
6. For a missing tool with no `install` command, give its `fix` (an install link) and stop.
