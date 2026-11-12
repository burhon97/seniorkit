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
2. `/seniorkit:init`. Expect: the stack summary, the list of files to create (CLAUDE.md, AGENTS.md,
   `.claude/settings.json`, 6 agents and 12 skills for `next-app-clean`, 4 agents and 6 skills for `go-api-clean`), a question, and **no file on disk yet** (`ls -a` in
   another terminal).
3. Answer "no". Expect: nothing written.
4. `/seniorkit:init` again and answer "yes". Expect: Claude Code asks permission for `seniorkit init --yes`;
   after you allow it, the files exist and `seniorkit doctor` is reported healthy.

## 2b. init in an empty folder

1. `mkdir /tmp/sk-new && cd /tmp/sk-new && git init -q`, start `claude` there.
2. `/seniorkit:init`. Expect: a plain-text question about what the project does and who uses it, with **no**
   list of languages or frameworks.
3. Answer "an app to share car trips and book bus tickets". Expect: at most three follow-up questions (parts
   needed, known language, constraints), each with a "Not sure" option, then one recommended stack with
   reasons, one alternative, and a question. No file on disk yet.
4. Accept. Expect: the toolchain check, the exact starter commands, a question, and still no file on disk.
   Answer "yes". Expect: only the starter is created (no database, no app code), `.gitignore` lists the
   dependency folder, and init continues with the usual stack summary and the question before writing.
5. Repeat, asking for a React + Vite frontend, in a folder that already holds `.claude/settings.local.json`.
   Expect: the starter lands in the folder root and `.claude/settings.local.json` is unchanged.
6. In a folder holding only `main.rs`, `/seniorkit:init` says the stack is not supported yet and asks nothing.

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

## 7. Missing binary

1. Start Claude Code with a PATH that has no `seniorkit`, run `/seniorkit:init`.
   Expect: the install command is printed and nothing else happens.
