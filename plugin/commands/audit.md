---
description: Score this project's AI setup, security, and code quality with SeniorKit and fix the top issues one at a time
argument-hint: "[--fail-under N]"
allowed-tools: Bash(seniorkit version:*), Bash(seniorkit audit --format json:*)
---

Audit the project with SeniorKit. Follow these steps in order.

1. **Check the CLI.** Run `seniorkit version --min-version 0.1.0`. If it is missing or too old, show the install or upgrade instructions and stop.
2. **Run the audit.** Run `seniorkit audit --format json $ARGUMENTS`.
   - If the CLI reports that `audit` is an unknown command, tell the user this seniorkit version does not include audit yet, suggest upgrading, and stop.
3. **Summarize:** the overall score, the score per category, and the "fix first" list (at most five findings: check id, file:line, one-line fix). Mention how many findings were suppressed, if any.
4. **Offer** to fix the top findings one at a time. Stop and wait for the answer.
5. For each finding the user accepts: show the planned edit, ask before applying it, apply only that edit, then move to the next. Never batch fixes, and never touch files unrelated to the finding.
6. After the fixes, run the audit again and report the new score.
