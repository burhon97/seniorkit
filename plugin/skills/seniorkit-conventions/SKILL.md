---
name: seniorkit-conventions
description: How to edit CLAUDE.md, AGENTS.md, and .claude/ files managed by SeniorKit without losing changes. Use whenever adding or changing a project rule, team convention, subagent, skill, or hook in a project with seniorkit markers or a .seniorkit/ directory.
---

# Working with SeniorKit-managed files

SeniorKit generates parts of this project's AI configuration and refreshes them with `seniorkit update`. Edit in the right place, or the change is reported as a conflict instead of applied.

## CLAUDE.md and AGENTS.md

- Text between `<!-- seniorkit:begin id=… -->` and `<!-- seniorkit:end id=… -->` is managed. Do not edit inside these markers.
- Put team rules **outside** the markers, for example under a `## Team rules` heading after the last managed block. SeniorKit never changes text outside the markers.
- Add a rule to both files when it applies to every agent. Each file is self-contained.
- If a managed rule is wrong for this project, tell the user: they can delete the whole block (it stays deleted) or edit it, which SeniorKit then keeps and reports. Do not edit it silently.

## .claude/agents and .claude/skills

- Files SeniorKit generated are listed under `files` in `.seniorkit/state.json`. To customize one, edit it in place: SeniorKit keeps hand-edited files and reports them, and only `seniorkit update --reset-block <file>` overwrites them.
- New agents and skills of your own: use names that SeniorKit does not generate, and they are never touched.
- Extra skills from the web (`/seniorkit:skills`) are the user's: each has a line in the "Extra skills" section of CLAUDE.md (outside the managed blocks) naming the agents that use it and its source commit. Add or remove that line together with the skill folder, and review any new version before updating it.

## .claude/settings.json

- Hooks whose command starts with `seniorkit hook` are SeniorKit's. Leave them in place; add other hooks and permissions next to them.
- If a SeniorKit hook blocks an action, read its message: it names the file and the fix. Fix the cause (move a secret to an environment variable, make the tests pass). Do not work around the hook, and never use `--no-verify`.
- A false positive in the secret scan is silenced with a `seniorkit:allow-secret` comment on that line, or an entry with a `reason` in `.seniorkit/secrets-allow.yaml`. Ask the user before adding either.

## docs/deploy.md

- `docs/deploy.md` records where the app runs: host, live URL, setting names (never values), the database provider, and how to redeploy and roll back. It belongs to the user; `/seniorkit:deploy` writes it with their agreement, and SeniorKit only links it.
- Never deploy, change live settings, or migrate the live database without the user's clear yes. When the code needs a new setting, add its name to `docs/deploy.md` and `.env.example` in the same change.

## docs/business.md

- `docs/business.md` holds the product's business logic: users and roles, core concepts, workflows, and business rules with stable ids (`BR-1`, `BR-2`, ...). It belongs to the user; SeniorKit never writes it, and only links it from CLAUDE.md and AGENTS.md.
- Follow its rules. When a task would change or break a rule, or a rule is missing or unclear, ask the user.
- Keep it current while coding: when the user changes the business logic, or a change adds or alters a role, workflow, or rule, update `docs/business.md` in the same change (keep existing ids, add new ones at the end) and tell the user what changed in it. Code and file must never disagree.

## plan/

- `plan/README.md` is the start of the task plan; it says whether the tasks are in `plan/` or in a project-management tool. It belongs to the user; SeniorKit never writes it and only links it from CLAUDE.md and AGENTS.md.
- Work on the current phase's tasks in order. When a task is done and its checks pass, mark it done (the checkbox in `plan/`, or its status in the tool) in the same change. Ask the user before adding, removing, or reordering tasks. When the phase is complete, suggest `/seniorkit:plan`.

## After changing the stack

When dependencies change the stack (new ORM, framework, auth library, test runner), suggest `/seniorkit:update` so the rules follow.
