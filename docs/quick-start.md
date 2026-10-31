# Quick start

SeniorKit runs on your machine. Your code never leaves it: only `seniorkit audit --upload` sends anything, and it sends audit metadata (scores, check IDs, file paths, line numbers), never source code.

## 1. Install the CLI

Until the first release is tagged, install from source (Go 1.27 or newer):

```sh
go install github.com/burhon97/senior-kit/cli/cmd/seniorkit@latest
seniorkit version
```

## 2. Add the Claude Code plugin (optional)

In Claude Code, run:

```text
/plugin marketplace add burhon97/senior-kit
/plugin install seniorkit@seniorkit
```

The plugin adds `/seniorkit:init`, `/seniorkit:update`, `/seniorkit:audit`, and `/seniorkit:doctor`. Each one shows you the planned changes and asks before writing anything.

## 3. Generate your AI setup

From your project root:

```sh
seniorkit init
```

SeniorKit detects your stack (TypeScript with React, Next.js, or Node; Go; or Python with Django, FastAPI, or Flask, managed by uv, Poetry, or pip), shows a diff of `CLAUDE.md`, `AGENTS.md`, and `.claude/`, and writes only what you approve. Your own text outside the SeniorKit blocks is never changed. Run `seniorkit update` after your stack changes.

In a monorepo, run it once at the repository root. Packages declared in `go.work`, package.json `workspaces`, `pnpm-workspace.yaml`, or uv's `[tool.uv.workspace]` are detected one by one, and `CLAUDE.md` lists each package's commands.

## 4. Audit your project

```sh
seniorkit audit
```

You get a score for security, AI setup, and quality, plus the fixes to make first. Use `--fail-under 80` to fail a CI job below a score.

## 5. Track scores in the dashboard

Create an API key on the **API keys** page, then run these (the dashboard fills in `<API_URL>` for you):

```sh
seniorkit login --api-url <API_URL>
seniorkit audit --upload
```

Before anything is sent, SeniorKit lists exactly which fields will be uploaded and asks you to confirm. Add `--print-payload` to see the JSON without sending it, or `--redact-paths` to replace file paths with hashes.
