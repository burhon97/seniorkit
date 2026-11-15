# 0014: Pick each task's model, and upgrade only with the user's OK

- Status: accepted
- Date: 2026-11-15

## Context

`seniorkit run` started every task on the user's default model, so a README task took the same
model as a payment integration, and every subagent of a task used it too. Running each task on
the cheapest model that can do it saves usage without losing quality. A stronger model costs
the user's usage faster, so upgrading must stay the user's decision, also inside a session:
Claude Code's Agent tool lets a session start a subagent on another model.

## Decision

- **Three tiers, mapped by the agent.** light, standard, and deep. Claude Code gets the `haiku`,
  `sonnet`, and `opus` aliases, which the installed version resolves to its latest models, so no
  model id is hardcoded. Codex gets low, medium, or high reasoning effort on the user's own model.
  `.seniorkit/models.json` can map a tier to a full model id, or to a Codex model.
- **One router inside the run engine.** It is not a second orchestrator: it picks the model in the
  order `--model`, the plan's `Model:` line, the user's rules, then the task (its size; words that
  mean architecture, security, money, migrations, concurrency, or debugging; database and
  dependency changes; and words for simple work such as docs, copy, or styling). The fast model
  only gets small work that also looks simple. `max` caps everything SeniorKit picks itself; only
  `--model`, the user's own choice, goes above it. With `auto: false`, only rules and `default`
  apply.
- **Every agent of a task uses the task's model.** Sessions get `--model`, and
  `CLAUDE_CODE_SUBAGENT_MODEL` with `CLAUDE_CODE_SUBAGENT_MODEL_FORCE=1`, which removes the Agent
  tool's model choice (checked with Claude Code 2.1.325: the forced session's Agent tool has no
  model parameter, and only the forced model ran). `--fallback-model` names the next cheaper
  model, never a stronger one.
- **Upgrades need an explicit yes.** An agent that finds its model too weak ends with
  `NEEDS-MODEL: <tier>: <reason>`, and is told not to for missing information
  (`NEEDS-DECISION`), failed commands or services, or bugs it can fix. The task stops as
  `needs-model`, with the current and requested model, the reason, and the extra tokens and
  usage. Nothing restarts it until the user runs `--approve-model`, `--reject-model`, or `--skip`;
  silence, a timeout, or another run without an answer leave it waiting. Each answer applies to
  one task (`all` to the requests waiting now) and is kept in the run's status. An approved task
  continues its own session on the stronger model, after the usage and the computer have room
  for it. A rejected one continues on its model and may not ask again: asking again blocks it.
  `escalation: never` declines every request at once. Approvals cannot be turned automatic.
- **Failures are sorted before anything changes.** An unavailable model restarts the task on the
  next cheaper one; a temporary service error (overloaded, 5xx, network) is retried once after two
  minutes; anything else fails as before. None of them upgrades the model.
- **Tokens.** Each task gets a token estimate (a first guess by size, then the mean of measured
  tasks per agent, tier, and size) and its usage-window cost is learned per tier. A task that uses
  more than `tokenBudgetFactor` (3) times its estimate is stopped and becomes a decision; on
  "continue" it gets the same allowance again. Sessions get short summaries of the finished tasks
  they depend on, and are asked to read the rules once and brief agents with only what they need.

## Codex

- **Models are discovered, not hardcoded.** Before a run (and its preview) SeniorKit starts
  `codex app-server`, the JSON-RPC interface Codex documents for clients, and asks `model/list`
  (the account's models, the default, and each one's supported and default reasoning efforts),
  `account/rateLimits/read` (the five-hour and weekly windows), and `account/read` (the plan). It
  uses no tokens. Codex versions without the app server fall back to a one-reply session and its
  session log, and get no `--model`. The report says where the usage came from; when Codex
  reports none, it is shown as not available, never estimated, and at most two tasks run.
- **Tier to model and effort.** A tier's model comes from `codex.tiers`, else (light tier,
  `codex.autoModel`) a smaller model the account offers, found by its name (mini, nano, small,
  lite, fast, flash), else `codex.model`, else Codex's default. The model list carries no
  capability ranking, so standard and deep use the same model with more reasoning unless the user
  maps them. The effort is the tier's (`low`, `medium`, `high` with `codex.autoEffort`, else the
  model's default), checked against what the model supports: an unsupported one becomes the
  nearest weaker supported level (or the weakest it has). SeniorKit never picks `max` or `ultra`
  itself. A model the account does not offer is never launched.
- **Enforced, not only asked.** Each task has a ceiling: the tier it started on, raised only by
  `--model` or an approved request; `start` refuses anything above it. Sessions get the model and
  effort as `--model` and `model_reasoning_effort`, and the same as
  `agents.default_subagent_model` and `agents.default_subagent_reasoning_effort`. Codex lets a
  spawn request another model and has no setting that pins it, so while a task runs SeniorKit
  reads the session logs of every Codex session working in the task's worktree (their
  `session_meta` folder and `turn_context` model and effort); a model or effort above the
  ceiling stops the task, which becomes a request the user approves, rejects, or skips.
- **Effort-only upgrades.** With `codex.effortUpgrade: "auto"`, more reasoning on the same model
  continues without asking; the default `ask` treats it like any upgrade. A different model always
  needs the user.
- **Tokens.** `turn.completed` input, cached input, output, and reasoning tokens are recorded
  per task. Running out of context and sandbox or permission refusals are their own failure kinds,
  and neither upgrades the model.
- **Sessions, not native subagents, per task.** Each task keeps its own `codex exec` session in
  its own worktree: tasks are merged one by one and must not share a checkout. Inside a task,
  `$seniorkit-build` uses Codex's own agents, which share the account's usage.

## Consequences

- `/seniorkit:build` is unchanged: in an interactive session the user's own model applies, and
  it never upgrades by itself.
- A light task's reviewers also run on the fast model. The rule keeps anything security,
  money, or data related off it, and the user can raise a task with a `Model:` line or a rule.
- The Codex watcher reads Codex's session logs, whose layout is not a documented interface; if
  it changes, the watcher sees nothing and the subagent defaults and the prompt remain.
- The words that steer the router are English. Plans in other languages fall back to size and
  the database and dependency checks.
