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

## Consequences

- `/seniorkit:build` is unchanged: in an interactive session the user's own model applies, and
  it never upgrades by itself.
- A light task's reviewers also run on the fast model. The rule keeps anything security,
  money, or data related off it, and the user can raise a task with a `Model:` line or a rule.
- The words that steer the router are English. Plans in other languages fall back to size and
  the database and dependency checks.
