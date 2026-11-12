---
description: Detect this project's stack and set up CLAUDE.md, AGENTS.md, subagents, skills, and enforcement hooks with SeniorKit; in an empty folder, ask what to build and create the starter first
argument-hint: "[--git-hooks]"
allowed-tools: Bash(seniorkit version:*), Bash(seniorkit doctor:*), Bash(seniorkit init --json --dry-run:*), Bash(seniorkit update --json --dry-run:*), Bash(ls -A:*), Read, Glob, Grep, Skill
---

Set up SeniorKit in this project. Follow these steps in order. Never edit the generated files yourself; the CLI writes them.

1. **Check the CLI.** Run `seniorkit version --min-version 0.1.0`.
   - Command not found: stop and tell the user to install it with `brew install burhon97/tap/seniorkit` or `go install github.com/burhon97/senior-kit/cli/cmd/seniorkit@latest`. Do not install it yourself.
   - Non-zero exit: show its message (it says how to upgrade) and stop.
2. **Preview.** Run `seniorkit init --json --dry-run $ARGUMENTS`. The JSON follows `schemas/cli-output.v1.json`.
   If `packs` is empty, go to step 3. Otherwise skip to step 4.
3. **New project.** Run `ls -A`. The folder counts as empty when it holds nothing but `.git`, `.claude`, `.DS_Store`, `.gitignore`, `.gitattributes`, `README*`, and `LICENSE*`.
   - **Not empty:** the stack is not one SeniorKit supports yet. Say so, list what it supports (Go; TypeScript with Next.js, React + Vite, Express, or Fastify; Python with Django, FastAPI, or Flask), and stop.
   - **Empty:** help the user choose a stack by talking about the project first. Never open with a list of languages or frameworks, and never create any file until step 3d. Each sub-step ends the turn; continue only after the user answers.
     - **3a. Understand the project.** Say the folder is empty and ask, in plain text, what they want to build: what it does and who will use it. If the user already described the project (in `$ARGUMENTS` or earlier in the conversation), skip this question.
     - **3b. Fill the gaps.** Ask only what the description leaves open and the stack choice depends on, at most three questions in one AskUserQuestion call, each with a "Not sure, recommend one" option:
       - the parts it needs: a web UI, an API for other clients (for example a mobile app), or both;
       - the language the user or their team already knows best, if any;
       - anything that rules a stack in or out: an existing database, a hosting platform, data or ML work (which favors Python).
       Skip this step when the description already answers these.
     - **3c. Recommend.** Propose one stack that SeniorKit supports, in a few lines: the language and framework of each part, the database you would add later, and why it fits what the user said (their language, the parts they need, the size of the project). Name one alternative and when it would be the better choice. If part of the project is outside SeniorKit's stacks (a native mobile app, for example), say so plainly and recommend a supported stack for the rest. Ask the user to accept the recommendation or change it.
     - **3d. Create the starter.** Check the toolchain: `go version` for Go, `node --version` for TypeScript, `uv --version` for Python. If it is missing, say how to install it and stop. Show the exact commands from the table below (for Go, propose `github.com/<user>/<folder name>` as the module path and let the user change it). For a project with several parts, create each part in its own folder (`api/`, `web/`) and run its commands there. Ask whether to run them, and wait for the answer.
     - After the user agrees, run only those commands, then make sure `.gitignore` lists the dependency folder (`node_modules/` or `.venv/`), adding the line if it is missing. Then go back to step 2. Never delete, move, or overwrite a file that was already in the folder, and do not add a database, application code, or other dependencies yet: they come after SeniorKit is set up, so its rules and hooks guide them.

   | Stack | Commands |
   |---|---|
   | Go API | `go mod init <module>`, then create `main.go` holding `package main` and an empty `func main() {}` |
   | Next.js | `npx -y create-next-app@latest . --ts --eslint --app --src-dir --use-npm --yes --disable-git` |
   | React + Vite | `npm create -y vite@latest sk-vite-tmp -- --template react-ts && cp -Rn sk-vite-tmp/. . && rm -rf sk-vite-tmp && npm pkg set name="$(basename "$PWD" | tr 'A-Z ' 'a-z-')" && npm install` (create-vite refuses a folder that is not empty, so it runs in a temporary folder; the package is then renamed after the real folder) |
   | Node API | `npm init -y && npm pkg delete scripts.test && npm pkg set type=module && npm install express && npm install -D typescript @types/node @types/express && npx tsc --init`, then create `src/index.ts` that starts an Express app on `process.env.PORT` (default 3000) |
   | FastAPI, Django, Flask | `uv init --app . && uv add <fastapi, django, or flask>` |

   These starters are deliberately minimal: they give SeniorKit a stack to detect, and the generated rules and hooks then guide the code Claude writes next. A project with only a manifest fails the commit checks (`go vet` and `tsc` find nothing to check), which is why Go and Node get one source file.
4. **Summarize** for the user, briefly:
   - the detected stack (`packs` and the main `facets`), and for a monorepo each entry of `workspaces` (its `dir` and `packs`);
   - each entry of `files` whose `status` is not `unchanged`: its path and status, and for CLAUDE.md and AGENTS.md which sections (`blocks`) change;
   - every entry of `conflicts` (hand edits that will be kept) and every `skipped` file with its `reason`;
   - that the hooks in `.claude/settings.json` will block writes and commits containing secrets, and commits whose lint, typecheck, or tests fail.
   Offer to show the full diff (each file's `diff` field). If nothing would change, say the config is up to date and go to step 8.
5. **Ask** whether to apply these changes, then stop and wait for the answer. Do not continue in the same turn.
6. **Apply** only after the user clearly agrees: run `seniorkit init --yes $ARGUMENTS` and report the files it wrote. If they decline or are unsure, change nothing.
7. **Verify.** Run `seniorkit doctor` and report each failed or warning check with its fix. A failed `on-path` check means the hooks cannot run until `seniorkit` is on PATH.
8. **Business logic.** SeniorKit also records the project's business logic in `docs/business.md` (what it does, users and roles, workflows, and business rules) so every agent follows it and keeps it current. Do this now as part of setup: load the `seniorkit:business` skill with the Skill tool and follow its steps from step 2. If it cannot be loaded, follow these essentials yourself: ask at most four questions at a time, each with a "Not sure, suggest something" option; for every unsure answer propose concrete options with a recommendation; show the full draft in the template sections (Product, Users and roles, Core concepts, Key workflows, Business rules numbered `BR-1`..., Out of scope, Open questions) with unconfirmed suggestions marked "(assumption)" and code-derived ones "(from code: `path`)"; write the file only after the user agrees. The user can say "skip" at any question, and then you mention `/seniorkit:business` for later.
   - **Project created in step 3:** the code holds no business logic yet. Ask about it, starting from the description the user gave in step 3a instead of asking again.
   - **Existing project without `docs/business.md`:** learn the business from the whole project first (models, routes, pages, permission checks, validation, tests, docs), draft the file from what the code shows, then ask only about gaps and ambiguities. If the code is still a starter with no domain, ask instead.
   - **`docs/business.md` exists:** check it against the code and report drift in both directions, with proposed updates; change it only after the user agrees.
   Because `seniorkit init --yes` already ran, linking the file is a `seniorkit update`, shown and confirmed as in `/seniorkit:business` step 7.
9. **Next.** For a project created in step 3, end by suggesting the first feature to build, based on the business workflows when they were recorded, including adding the database you recommended, and say to run `/seniorkit:update` after adding it so the database rules and skills are added. Do not start building until the user asks.
