# SeniorKit plugin for Claude Code

A thin layer over the `seniorkit` CLI: every command runs the CLI with `--json --dry-run`, summarizes the
planned changes, asks you, and only then runs it with `--yes`. Writing still needs your normal Claude Code
permission for `seniorkit … --yes`, so nothing changes without two confirmations.

## Install

1. Install the CLI: `curl -fsSL https://burhon97.github.io/seniorkit/install.sh | sh` (macOS and Linux),
   `irm https://burhon97.github.io/seniorkit/install.ps1 | iex` (Windows PowerShell), or
   `go install github.com/burhon97/seniorkit/cli/cmd/seniorkit@latest`.
2. Install the plugin in Claude Code:

   ```text
   /plugin marketplace add burhon97/seniorkit
   /plugin install seniorkit@seniorkit
   ```

   From a local clone instead, run `/plugin marketplace add ./` in the repository root.

## Versions

The plugin version (in `.claude-plugin/plugin.json` and the marketplace entry) matches the CLI release
it was tested with. Every command first runs `seniorkit version --min-version X`, so an older CLI stops
with upgrade instructions instead of failing halfway. A test in `cli/test/plugin` keeps these in sync.

## Commands

| Command | What it does |
|---|---|
| `/seniorkit:init [--git-hooks]` | Detect the stack and generate CLAUDE.md, AGENTS.md, `.claude/` agents and skills, and enforcement hooks. |
| `/seniorkit:update` | Show what changed in the stack and refresh the generated config. |
| `/seniorkit:audit [--fail-under N]` | Score security, AI setup, and quality, then fix the top findings one at a time. |
| `/seniorkit:doctor` | Check the CLI, config, hooks, and tools, and install the missing tools you approve. |
| `/seniorkit:plan [what to plan]` | Create the task plan: an MVP for a new project, the next phase when one is done, or a plan for existing code. Saves it in your project-management tool (Jira, Notion, Trello, ...) if you agree, otherwise in `plan/`. |
| `/seniorkit:build [T-n \| feature \| undo]` | Build the next plan task with the agent team: the dev agent builds it, test-writer tests it, reviewers and security check it, qa-engineer tests the running app (when the project has one). Then it ticks the task off and saves a checkpoint (a git commit); `undo` reverts the last task. |
| `/seniorkit:optimize [scope] [plan \| undo]` | Senior architect, performance, and DevOps pass over the whole project (or one scope: `architecture`, `performance`, `frontend`, `backend`, `database`, `build`, `dependencies`, `deployment`). Measures a baseline (check and build times, shipped JavaScript, CSS, and binaries, dependencies), has the owning agents find real bottlenecks, applies the safe fixes, asks before risky ones (migrations, API or infrastructure changes), and reports measured gains apart from estimates. `plan` only reports; `undo` reverts the last optimization checkpoint. `/seniorkit:audit` and `/seniorkit:deploy` recommend it, with the areas to cover, when `seniorkit optimize --suggest` finds leads. |
| `/seniorkit:run [status]` | Build several plan tasks at the same time. SeniorKit picks the tasks that don't depend on or conflict with each other and starts as many as your Claude plan and remaining usage allow, so no agent runs out halfway; it pauses at a limit and continues after the reset, and merges each finished task as one checkpoint. |
| `/seniorkit:deploy [host \| redeploy]` | Senior DevOps engineer that puts the app online: checks it is ready for real users, recommends a host, sets settings, secrets, and the database without leaking them, deploys a preview then production after you agree, checks the live site, and records redeploy and rollback in `docs/deploy.md`. |
| `/seniorkit:skills [agent or topic]` | Upgrade the agent team from the web: for each built-in agent SeniorKit wrote, search for a better agent and the skills it needs (for example payments or browser tests), review every file for safety and quality, and install only the ones you approve. Run it again to check them for updates. |
| `/seniorkit:agent [create \| update <agent>\|all \| remove <agent>]` | Create an agent of your own (for example a payments expert) with you, change how one agent, several, or all of them work, or remove one. Shows each draft or change and installs it only after you agree. |
| `/seniorkit:business` | Record the project's business logic (users, roles, workflows, rules) in `docs/business.md`; asks you, and drafts it from the code when you are not sure. Every agent follows it. |
| `/seniorkit:analyse [area]` | Senior Business Analyst review: finds gaps, contradictions, missing edge cases, and business risks in the business logic, checks every rule against the code and tests, and ranks what to fix. Read-only. |

The `seniorkit-conventions` skill teaches Claude to put your own rules outside the managed blocks, so
`update` never conflicts with them.

Manual test script: [TESTING.md](TESTING.md).
