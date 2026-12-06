---
description: Refresh SeniorKit's generated config after the project's stack changed (new ORM, framework, test runner, ...)
allowed-tools: Bash(seniorkit config get audience:*), Bash(seniorkit version:*), Bash(seniorkit doctor:*), Bash(seniorkit update --json --dry-run:*)
---

Refresh the SeniorKit config. Follow these steps in order. Never edit the generated files yourself. Keep every message short and in plain words: lead with the result, explain technical terms in a few words, and skip anything the user does not need to decide or act.

**Audience.** Before your first question, run `seniorkit config get audience --json` and follow its `guidance` in every question, summary, and approval in these steps. Where a step below asks something the guidance says to decide yourself, decide it with a safe default and name the choice and why in one plain line instead of asking. The guidance never removes a question about money, data loss, anything that cannot be undone, or security. If the command fails, start in everyday words and match the user's level.

1. **Check the CLI.** Run `seniorkit version --min-version 0.2.0`. If it is missing or too old, show the install or upgrade instructions from its output and stop.
2. **Preview.** Run `seniorkit update --json --dry-run`.
   - Exit 1 with "run `seniorkit init` first": tell the user to run `/seniorkit:init` and stop.
3. **Summarize** for the user:
   - what changed in the stack: `since.facetsAdded` and `since.facetsRemoved` (for example "+ orm: prisma");
   - the rule changes: `since.rulesAdded` and `since.rulesRemoved`;
   - each file whose `status` is not `unchanged`, including generated files being deleted because they no longer apply;
   - every entry of `conflicts`: hand edits that are kept. Explain they can be overwritten with `--reset-block` (the CLI output names the exact flag).
   If no file would change, say the config is up to date and stop.
4. **Ask** whether to apply, then stop and wait for the answer.
5. **Apply** only after the user clearly agrees: run `seniorkit update --yes` and report the files written.
6. **Verify.** Run `seniorkit doctor` and report failed or warning checks with their fixes.
7. **Business logic.** If `docs/business.md` does not exist, add one line saying `/seniorkit:business` records the project's business logic so the agents follow it. If the stack change suggests the business changed too (a new database, new routes, or new roles), suggest running `/seniorkit:business` to update it.
8. **Agent team.** `team` in the JSON lists each member and whose agent it has (`agent`: `builtin`, `own`, or `none`). A new member (for example a new backend side, or a QA engineer after adding a server) gets SeniorKit's built-in agent in this update. Say that in one line, and when there is a new member, a new framework or ORM, or a member with `none`, offer `/seniorkit:skills`, which looks for better agents and for the skills they need on the web and installs only what the user approves.
9. **Plan.** If `plan/README.md` does not exist, add one line saying `/seniorkit:plan` creates a task plan. If it exists and the stack change suggests new work (a new database, new routes), suggest updating the plan.
