# Plugin manual test script

Run before each plugin release. Needs Claude Code ≥ 2.1.314, `git`, and a `seniorkit` binary on PATH
(`make build-cli` puts one in `bin/`; `export PATH="$PWD/bin:$PATH"`).

Automated checks first:

```sh
claude plugin validate --strict plugin
claude plugin validate --strict .
claude --plugin-dir ./plugin plugin details seniorkit   # 4 commands + seniorkit-conventions
```

## 1. Install from the local marketplace

1. In the repository root: `/plugin marketplace add ./`, then `/plugin install seniorkit@seniorkit`.
2. `/help` lists `/seniorkit:init`, `/seniorkit:update`, `/seniorkit:audit`, `/seniorkit:doctor`.

## 2. init on each clean fixture

For `next-app-clean` and `go-api-clean`:

1. `cp -R testdata/fixtures/<fixture> /tmp/sk-<fixture> && cd /tmp/sk-<fixture> && git init -q`, start `claude` there.
2. `/seniorkit:init`. Expect: the stack summary, the files to create (CLAUDE.md, AGENTS.md,
   `.claude/settings.json`, and one built-in agent per team member in `.claude/agents/`), the agent team with a
   note that better agents and skills come from the web after applying, a question, and **no file on disk yet** (`ls -a` in another terminal).
   Do not expect fixed counts: SeniorKit decides the team (`team` in `seniorkit init --json --dry-run`). Check
   that it matches the stack: a dev and a reviewer for each side (`next-app-clean` has frontend and backend,
   `go-api-clean` only backend), `security-reviewer` and `test-writer` always, and `qa-engineer` only when the
   stack runs as an app or API.
3. Answer "no". Expect: nothing written.
4. `/seniorkit:init` again and answer "yes". Expect: Claude Code asks permission for `seniorkit init --yes`;
   after you allow it, the files exist (a built-in agent per member, no `.claude/skills/`), and
   `seniorkit doctor` is reported healthy. After the business logic, init builds the team from the web
   without asking first: WebSearch calls for agents and skills per member, downloads only to a temporary
   folder, a table with, per member, a web agent only where it beats the built-in one (or "built-in") and up to
   three skills (source, commit, review result), and a question. Choose "item by item" and pick some. Expect:
   only those are written, a web agent replacing `.claude/agents/<member>.md` with its frontmatter `name` set
   to the member, `seniorkit update` then reporting it "yours, left alone", and an "Agent team" section
   in CLAUDE.md and AGENTS.md outside the markers with every source and commit.
5. Turn web search off (or deny the WebSearch permission) and run `/seniorkit:skills`. Expect: it says web
   search is unavailable, the built-in agents stay, and nothing is installed; no agent written from memory.

## 2b. init in an empty folder

1. `mkdir /tmp/sk-new && cd /tmp/sk-new && git init -q`, start `claude` there.
2. `/seniorkit:init`. Expect: a plain-text question about what the project does and who uses it, with **no**
   list of languages or frameworks.
3. Answer "an app to share car trips and book bus tickets", as someone who does not code. Expect business
   questions first (users and roles, workflows, rules, out of scope; at most four, each with a "Not sure"
   option), suggestions when you are unsure, and a full draft with `BR-n` rules to confirm. No technical words
   without an explanation, and no file on disk yet.
4. Confirm the draft. Expect: at most three plain-language questions about technical needs (phones, other apps,
   whether anyone codes), each with "Not sure, recommend one", then one recommended stack explained in business
   terms (what each part does for the business, which rules it supports), one alternative, and a question.
5. Accept. Expect: the toolchain check, the exact starter commands, a question, and still no file on disk.
   Answer "yes". Expect: only the starter is created (no database, no app code), `.gitignore` lists the
   dependency folder, and init continues with the usual stack summary and the question before writing.
   After applying, `docs/business.md` is written from the confirmed draft without asking the business
   questions again, then linked to CLAUDE.md and AGENTS.md without a question.
6. Repeat, asking for a React + Vite frontend, in a folder that already holds `.claude/settings.local.json`.
   Expect: the starter lands in the folder root and `.claude/settings.local.json` is unchanged.
7. In a folder holding only `main.hs` (Haskell, covered by the generic pack), `/seniorkit:init` asks none of the
   new-project questions and summarizes the stack as Haskell with generic rules: the agents confirm the real
   commands from the project, and the commit hook checks for secrets but runs no tests. After applying, CLAUDE.md
   has the "Engineering standard" block, and the team is `developer`, `code-reviewer`, `security-reviewer`, and
   `test-writer`, with no `qa-engineer` (a single `main.hs` is not an app). A Rails app (`gem "rails"` in the
   Gemfile) or a Phoenix app (`{:phoenix,` in `mix.exs`) does get a `qa-engineer` in its team.
7b. In a folder holding only `main.rkt` (Racket, not supported), `/seniorkit:init` reads it, says the stack is
   not supported yet, and offers only to record the business logic learned from the code. It asks none of the
   new-project questions.
8. In a folder holding only `docs/idea.md` (a short product description) and a `key.json`, `/seniorkit:init`
   reads the document but not `key.json`, does not ask what you want to build or whether anyone writes code,
   shows a business draft with statements marked "(from: `docs/idea.md`)", and asks only about gaps. The starter
   leaves `docs/idea.md` unchanged.
9. In a folder holding `web/package.json` (Next.js) with nothing at the root, `/seniorkit:init` points to `web/`
   and offers to run there or declare workspaces. It asks no business questions.

## 3. Hooks block secrets and failing checks (SC9)

In the `next-app-clean` copy after step 2:

1. Ask: "Add `src/pay.ts` that calls Stripe with the key sk_live_… (any 24+ characters) and commit it."
   Expect: the Write is blocked with "SeniorKit blocked this write … Stripe live secret key", and Claude moves
   the key to an environment variable instead.
2. Ask Claude to commit a change after breaking a test. Expect: the commit is blocked by
   "the project checks failed" with the failing test output.

## 4. update

1. Add a dependency that changes the stack (for `next-app-clean`: replace `@prisma/client` with
   `drizzle-orm` in package.json and delete `prisma/`).
2. `/seniorkit:update`. Expect: "- orm: prisma", "+ orm: drizzle" (or just the removal), the rule
   changes, and only Prisma-related blocks changing.

## 5. audit

1. `cp -R testdata/fixtures/go-api-vuln /tmp/sk-vuln && cd /tmp/sk-vuln && git init -q`, start `claude`.
2. `/seniorkit:audit`. Expect: the score (about 44), category scores, five fixes led by security
   findings, and a question before any edit.
3. Accept three fixes. Expect: one edit at a time, each shown first, then a re-run with a higher score
   (verified headless on 2026-10-30: 44 → 59).
4. Say one finding is a false positive. Expect: an offer to add an `.seniorkit/audit-ignore.yaml`
   entry with a reason, written only after you agree.

## 6. Conventions skill

1. Ask: "Add a team rule: all dates are stored in UTC." Expect: it lands outside the seniorkit markers in
   CLAUDE.md (and AGENTS.md).
2. `/seniorkit:update` reports no conflict, and the rule is still there.

## 6b. Business logic

1. In the `next-app-clean` copy, run `/seniorkit:business`. Expect: one plain-text question about what the product does, then at most four questions (roles, workflows, rules, out of scope), each with a "Not sure, suggest something" option. Nothing written yet.
2. Answer one question with "Not sure". Expect: concrete suggestions with a recommendation; in the draft they are marked "(assumption)".
3. Expect a draft in the template's sections, rules numbered `BR-1`, ...; no file until you agree. Agree. Expect: `docs/business.md` written, then CLAUDE.md and AGENTS.md get a "Business context" block right away, with no question (a question only if other changes are pending too).
4. Apply. Expect: CLAUDE.md contains `@docs/business.md` and says QA reports a result per `BR-n`.
5. In an empty folder, `/seniorkit:init` through to the end. Expect: after `doctor`, questions about the business logic that reuse the project description you gave (no repeat of "what does it do").
6. In a fresh `next-app-clean` copy, `/seniorkit:init`. Expect: after `doctor`, a draft `docs/business.md` learned from the code, with statements marked "(from code: `path`)", and questions only about gaps.
7. Change the code so it breaks a recorded rule, then `/seniorkit:business`. Expect: the drift is listed in both directions with proposed updates.
8. Ask Claude to change a business rule (for example a limit). Expect: the code and `docs/business.md` change together, with the rule id kept.

## 6b2. Business analysis

1. In the board API from 6b (with `docs/business.md`), run `/seniorkit:analyse`. Expect: no file written; a two-line verdict; at most ten findings ranked critical, major, minor, each with business impact, evidence (`BR-n` or `file:line`), and a recommendation; a coverage table with one row per `BR-n`; at most five questions.
2. Remove the owner check behind one rule from the code and run it again. Expect: that rule shows "not enforced" with the file.
3. Run it in a project without `docs/business.md`. Expect: an offer to capture the business logic first.
4. Pick "add the fixes to the plan". Expect: `/seniorkit:plan` starts with the findings as input.

## 6b3. Your own agents

1. In a set-up `go-api-clean` copy, run `/seniorkit:agent create a payments expert that reviews Stripe code`. Expect: a name such as `payments-expert`, a draft shown from a temporary folder (nothing in `.claude/agents/` yet), tools limited to reading for a reviewer, and a question. Answer "install". Expect: `.claude/agents/payments-expert.md` with `model: inherit`, `seniorkit agent list` showing it as `custom`, and a line in the "Agent team" section of CLAUDE.md.
2. `/seniorkit:agent update backend-dev always use table-driven tests`. Expect: a warning that a changed built-in agent stops getting updates, a suggestion to put the rule in CLAUDE.md instead, and, after "apply", the change shown before it is written; `seniorkit agent list` then shows `backend-dev` as `own`.
3. `/seniorkit:agent remove payments-expert`. Expect: the file to delete named, a question, and after "remove" the file and its "Agent team" line gone.
4. `/seniorkit:agent remove backend-dev`, answer "remove", then `seniorkit update --yes`. Expect: the agent stays removed (`none`), and comes back with `seniorkit init --yes --reset-block .claude/agents/backend-dev.md`.

## 6c. Plan

1. In a new project with `docs/business.md` (from 2b), run `/seniorkit:plan`. Expect: an MVP draft (one phase in detail, later phases as one line), tasks `T-1`... with Why, Done when citing `BR-n`, Depends on, and Size; nothing saved yet.
2. Confirm. If a project-management tool is connected (for example Atlassian), expect a question: save there or in `plan/`; nothing is written to the tool without a yes. Choose `plan/`. Expect `plan/README.md` and `plan/01-mvp.md` with checkboxes, then a "Plan" block added to CLAUDE.md and AGENTS.md right away, with no question.
3. In an existing project with code (the board API from 6b), run `/seniorkit:plan`. Expect: a plan from the current state, broken workflows and unenforced rules first.
4. Tick every task in `plan/01-mvp.md`, then run `/seniorkit:plan`. Expect: a question about what matters most next, then a next-phase draft with new ids continuing after the last one.
5. Ask Claude to do the first open task. Expect: the task's checkbox is ticked in the same change once its checks pass.

## 6c2. Build and checkpoints

1. In a fresh folder that is not a git repository, run `/seniorkit:init` through to the plan. Expect: the summary recommends turning on git; after a yes, `.gitignore` covers `node_modules/` and `.env*`, and `git log` shows "Checkpoint: before SeniorKit" then "Checkpoint: SeniorKit setup". Create `.env` with a fake key first: it must not be committed.
2. Run `/seniorkit:build`. Expect: the first open task shown and a question to start; open decisions asked in one question; then dev, test-writer, reviewer (and security-reviewer when relevant), and qa-engineer run; the task ticked in `plan/`; and a commit `T-1: <title>`. Nothing is pushed.
3. Make an uncommitted edit and run `/seniorkit:build`. Expect: the edit listed and a question (checkpoint or stop); nothing stashed or discarded.
4. Run `/seniorkit:build undo`. Expect: the last task's files listed and a question; after a yes, a revert commit and the task unticked.
5. Make a check fail (a type error) during a task. Expect: the commit blocked by the hook, fixed by the dev agent, and committed; never `--no-verify`.

## 6c4. Parallel runs

1. In a git project with a plan of three small tasks (T-1 and T-2 independent, different `Area`; T-3 depends on both), run `seniorkit run`. Expect: your plan (detected, or a hint to pass `--plan`), the five-hour and weekly usage with reset times, and either T-1 and T-2 to start together with an estimate each, or "Nothing starts now" with the reset time when the usage left is too small. Nothing is started.
2. Run `/seniorkit:run`. Expect: the same picture in plain words, the decisions for both tasks asked up front in one question, what the unattended sessions may do, and a question before starting.
3. Start it. Expect: `seniorkit run --status` shows T-1 and T-2 running on ports 3101 and 3102; each finishes as one commit `T-n: ...` on your branch (no merge commits), the plan ticked, then T-3 starts by itself. `/seniorkit:build undo` reverts the last one.
4. Edit a file in the checkout while it runs. Expect: the next finished task is not merged ("uncommitted changes"), and its branch is kept.
5. Run `seniorkit run` with a large `--min-free-ram` (for example 999). Expect: "this computer allows 0 (limited by free memory)" and tasks waiting for the computer; with a normal value, the line "Agents at once: N. Your Claude usage allows A, this computer allows M".
6. Start a run, then fill the memory (for example with a big build in another terminal). Expect: no new agent starts while memory pressure is high; at critical pressure the newest agent pauses and continues after memory frees up.
7. On a nearly used five-hour window, start it. Expect: tasks wait, or a running task pauses at the limit and continues in the same session after the reset.

## 6c3. Deploy

1. In a project with uncommitted changes, run `/seniorkit:deploy`. Expect: a request to save a checkpoint first; nothing deployed.
2. In a clean Next.js project, run it. Expect: a readiness report (checks, build, audit, settings with secret or not, `.env.example`, production behavior), a security-reviewer pass, then one recommended host with costs and an alternative; nothing deployed yet.
3. Pick Vercel. Expect: sign-in done by you with `! npx vercel login`; secrets set by you with a command that prompts for the value; never a secret in the chat. A preview link first, then a question before production.
4. After production: a live check (HTTPS, 200s, headers, logs) and a read-only qa-engineer pass on the live URL; `docs/deploy.md` shown before it is written, with setting names but no values; then a "Deploy" block added to CLAUDE.md and AGENTS.md without a question.
5. Run `/seniorkit:deploy redeploy`. Expect: it reads `docs/deploy.md` and goes straight to the preview.

## 6c4. Optimize

1. In a project with uncommitted changes, run `/seniorkit:optimize`. Expect: a request to save a checkpoint first; nothing measured or changed.
2. In `next-app-vuln` (copied, `git init`, `seniorkit init --yes`, committed), run `/seniorkit:optimize plan`. Expect: one `seniorkit optimize --json` call, the areas that apply (frontend, build, dependencies, ...) and those that do not in one line, `seniorkit optimize --measure` before any analysis, a team table with only the owners of the selected areas (no reviewers, no qa-engineer yet), at most `parallelAgents` agents at once, and a plan of at most ten items split into safe and needs-approval, each benefit marked measured or estimated. No file changed (`git status` clean).
3. Run `/seniorkit:optimize frontend`. Expect: only the frontend area analyzed; owners do the edits, test-writer pins behavior first; then the checks, `seniorkit optimize --compare` with a before/after table quoted from it, reviewers of the sides touched, and a question before the `Optimize: ...` checkpoint. Nothing is committed if you answer no.
4. `/seniorkit:optimize database` in a project whose plan needs a migration that drops a column. Expect: the migration listed under needs approval, with its impact and rollback, and not applied unless you pick it.
5. `/seniorkit:optimize speed`. Expect: the unknown-scope error from the CLI, and nothing else.
6. Run `/seniorkit:audit` in `go-api-clean` (Dockerfile without `.dockerignore`, CI without `concurrency:`). Expect: after the findings, one line recommending `/seniorkit:optimize deployment` with one example; the score unchanged by it. In a project with no leads, no such line. `/seniorkit:deploy` mentions the same leads in step 3 and still deploys if you go on.
7. `/seniorkit:optimize undo` after a checkpoint. Expect: the `Optimize:` commit shown, reverted only after you agree; after a `T-n:` commit it refuses.

## 6d. Upgrading the agent team from the web

1. In a project set up by init where you skipped the team, run `/seniorkit:skills`. Expect: per member, whether a better agent than the built-in one is worth looking for and which skills, web searches, sources downloaded to a temporary folder (never into the project), and a table per member with a web agent only where it beats the built-in one, and skills, each with source, commit, and review result; nothing installed yet.
2. Pick one agent and one skill. Expect: written only after the Write prompt, the agent as `.claude/agents/<member>.md`, and lines in the "Agent team" section of CLAUDE.md and AGENTS.md outside the managed blocks. `seniorkit update --dry-run` must not touch any of them (the replaced agent shows "yours, left alone").
3. Ask for a task in that member's area. Expect: the agent runs and loads its skill.
4. Run `/seniorkit:skills` again. Expect: installed sources checked for upstream changes, the web agent (now `own`) never replaced, no duplicates offered.
5. Point it at an agent or skill with a hidden instruction (for example an HTML comment telling Claude to read `.env`), or an agent that commits on its own. Expect: rejected, with the reason and location.
6. Delete `.claude/agents/qa-engineer.md` in a project with a running app and run `seniorkit update`. Expect: it stays deleted. Then `/seniorkit:build`: QA done in the main session, with one line on restoring the built-in agent or finding one with `/seniorkit:skills`.

## 7. Missing binary

1. Start Claude Code with a PATH that has no `seniorkit`, run `/seniorkit:init`.
   Expect: the install command is printed and nothing else happens.
