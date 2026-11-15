---
description: Check that SeniorKit's CLI, config, hooks, and tools work in this project
allowed-tools: Bash(seniorkit version:*), Bash(seniorkit doctor:*)
---

Keep every message short and in plain words: lead with the result, explain technical terms in a few words, and skip anything the user does not need to decide or act.

1. Run `seniorkit doctor --json --min-version 0.1.0`. If `seniorkit` is not found, tell the user to install it with `brew install burhon97/tap/seniorkit` or `go install github.com/burhon97/senior-kit/cli/cmd/seniorkit@latest`, and stop.
2. Report `healthy`, then each check whose `status` is `fail` or `warn`, with its `message` and `fix`. Group failures first. Keep passing checks to a one-line count.
3. Offer to run the fixes that are SeniorKit commands (for example `seniorkit update`). Run nothing else, and do not install tools without asking.
