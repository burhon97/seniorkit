# ADR-0012: Parallel runs sized to the user's Claude usage limits

- Status: accepted
- Date: 2026-11-14

## Context

`/seniorkit:build` builds one task at a time with the agent team. Many tasks of a plan do not
depend on each other, so building them at once finishes a phase sooner. But Claude subscriptions
have five-hour and weekly usage limits: start too many sessions on a Pro plan and they all stop
halfway, the tasks stay unfinished, and the user cannot tell what was done. The number of parallel
tasks must follow the user's plan and the usage they have left, and a task that reaches a limit
must not lose its work.

## Decision

- **The CLI orchestrates; `/seniorkit:build` stays unchanged.** `seniorkit run` starts one headless
  Claude Code session per task (`claude -p "/seniorkit:build T-n"`, stream-json), each in its own
  git worktree in the user cache dir, with the untracked env files copied and its own port. A thin
  `/seniorkit:run` command asks the user's decisions for all tasks up front and starts it. Real
  processes, not subagents in one session, so one task reaching a limit or crashing does not stall
  the others, and the run survives the session that started it.
- **Usage comes from Claude Code, not from guesses about token budgets.** Headless sessions emit a
  `rate_limit_event` with the five-hour and weekly utilization (0 to 1, relative to the user's own
  plan) and reset times. A one-turn probe reads it before starting; running sessions update it.
  Anthropic does not publish token limits per plan, so SeniorKit never computes them.
- **Cost per task is learned.** Until a task of a size has been measured on the user's plan, the
  cost is a prior from the plan tier (read from Claude Code's cached account fields, which are
  undocumented, so unknown values fall back to asking or `--plan`). After each merged task, the
  rise in utilization, split by how many tasks ran alongside, is recorded in
  `run-history.json` in the user config dir; estimates are the mean of the last five plus 20%.
- **Selection.** In plan order, start ready tasks while the estimated cost of the running and new
  tasks fits under the utilization with a 10% five-hour and 5% weekly reserve, never two that
  conflict (same `Area`, or one that touches the database or dependencies), at most four. A task
  larger than a whole window starts alone in a mostly fresh window. When nothing fits, the run waits
  for the reset instead of starting sessions that would stall.
- **The computer is the second limit.** Before starting and every 15 seconds, the run reads free
  memory and memory pressure (vm_stat and the kernel pressure level on macOS, `/proc/meminfo` and
  PSI on Linux, CIM on Windows), CPU cores, load, and busy CPU, free disk where worktrees go, and
  each agent's processes (its process group via `ps` on macOS and Linux, its job object on
  Windows). The machine capacity keeps a quarter of the CPU,
  the larger of 2 GiB and 15% of RAM, and 5 GiB of disk free (all configurable), and divides the
  rest by one agent's footprint: a guess of 1.5 GiB and one core until measured, then a running
  average of the agents' peak memory and CPU, plus the measured size of the checkout per worktree.
  Running agents reserve the part of their footprint they have not used yet, so a burst of starts
  cannot overcommit the machine. The run uses `min(usage capacity, machine capacity, --max)`; an
  unreadable resource or unreported usage counts as two. Memory pressure stops new starts; critical
  pressure for 30 seconds pauses the newest agent (never the last one), which resumes in its session.
- **Nothing is lost.** A session that reaches a limit is paused and resumed in the same session
  (`--resume`) after the reset. A session that needs the user ends with `NEEDS-DECISION:`; the next
  run answers it with `--decide`. Branches of tasks that conflict or fail are kept.
- **Integration keeps the checkpoint model.** A finished task is rebased in its worktree and
  fast-forwarded onto the user's branch, so each task is one commit `T-n: ...` that
  `/seniorkit:build undo` can revert. The checks run after each merge; on failure the branch is
  reset to before the merge (the task keeps its branch). The checkout must stay clean during a run.

## Consequences

- Unattended sessions run with an allowlist (`--allowedTools`: file edits, agents, the package
  manager and checks, local git without push, docs lookups) and `acceptEdits`; the SeniorKit hooks
  still block secrets and failing checks on every commit. `/seniorkit:run` shows this before
  starting.
- The rate-limit event and the account fields are Claude Code internals; if they change, the run
  falls back to the parallel cap alone (usage "not reported") and the plan prior or `--plan`.
- Estimates are wrong at first for unusual projects; the 20% margin, the reserve, and pausing at the
  limit bound the damage, and the history corrects them after a few tasks.
- Rebasing parallel work can conflict; such tasks need `/seniorkit:build` on their own.
