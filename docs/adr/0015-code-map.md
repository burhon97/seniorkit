# 15. A Graphify code map gives each task its context

Date: 2026-11-16 · Status: accepted

## Context

Every task of `seniorkit run` starts a fresh Claude Code or Codex session, and its agents begin by exploring the project to find the files the task touches. Parallel tasks repeat the same exploration, and that costs tokens without changing the result.

Graphify (`pip install graphifyy`, CLI `graphify`; checked against 0.9.63) builds a graph of a codebase: files, functions, classes, and their imports and calls. Its `extract --code-only` mode parses the code locally with tree-sitter and makes no AI calls. It writes the graph as NetworkX node-link JSON (`graphify-out/graph.json`), and with the same `--out` folder it re-reads only the changed files. Its `query`, `affected`, and `explain` commands print text only, and `query` follows edges through shared package nodes (`react`, `next`), so on a small Next.js app a question about one page pulled in every page.

## Decision

- **One provider-independent layer** (`cli/internal/codemap`) builds the map, keeps it current, and selects context. Claude Code and Codex get the same text in their prompt and use the same `seniorkit context` command. No MCP server, tool schema, or provider API is involved.
- **Graphify builds the map, and SeniorKit queries it.** SeniorKit runs `graphify extract <snapshot> --code-only --no-cluster --out <cache>` and reads `graph.json` itself, because it needs structured, budgeted results that the text commands don't give.
- **The map is of a commit, never the checkout.**
  - The snapshot is `git archive <commit>` in `<cache>/maps/<repo>/src`, written file by file so unchanged files keep their timestamps and Graphify re-reads only what changed. Deleted files are removed from it.
  - Env files (`secrets.IsEnvFile`), keys, certificates, credential files, symlinks, and files over 2 MB are left out.
  - Nothing is written to the project or its worktrees, and the user's uncommitted changes are never read.
  - The cache is keyed by the repository's shared git folder, so worktrees share it. `state.json` records the commit and the Graphify version, and a map is reused only when both match.
  - A run updates the map whenever its branch moves, which every merge does, so later tasks see earlier tasks' work.
- **No AI keys reach Graphify.** Its environment drops `*_API_KEY`, `*_BASE_URL`, `ANTHROPIC_*`, and `OPENAI_*`, so even a changed flag cannot send code anywhere.
- **Selection follows the task.**
  1. The task's words are its title, Why, Done when, and Area. Size, Depends on, and Model lines are dropped.
  2. Words are split on camelCase and snake_case, plurals are folded, and stop words are removed.
  3. Files are scored by the words their path and symbols match, each weighted by how rare it is (IDF), with path matches counting twice.
  4. The best files, up to `maxFiles` and at least half the top score, are the task's files, with their matching symbols and lines.
  5. Then come the files they use, the files that use them, and their tests (by edge, or by name).
  6. Package nodes (`ref_*`) and non-code files are never followed.
- **Budget.** The context is capped at `budget` tokens, estimated at 4 characters a token, with a default of 1,500. The task's own files always stay, with fewer symbols when the budget is tight. Linked files are kept in order of role (uses, used-by, test) and then by how many task files they link to. The rest are counted, and the agent is told how to ask for them.
- **Prompt.**
  - Only a new session gets the context; a resumed one already has it.
  - The context is marked as data, never instructions. Labels lose control characters and backticks, and paths outside the repository are dropped.
  - Agents must read a file before changing it and trust the file over the map.
  - Sessions get `SENIORKIT_MAP` and `SENIORKIT_MAP_COMMIT`, so `seniorkit context "<question>"` answers from the run's map without building. This works in Codex's sandbox. If the map moved on to a newer commit, the answer says so.
- **Fallback.** If Graphify is missing, off (`.seniorkit/context.json` `"graphify": "off"`), fails, times out (5 minutes), or writes no usable map, the run goes on as before. The reason is logged once per commit and shown in the report, and the prompt never mentions a map.
- **Metrics.**
  - Per task: the files and estimated tokens its prompt got (`context`).
  - Per run: builds, reuses, lookups, the code files mapped, and their estimated size.
  - The tokens each task used are measured by the provider, as before.
  - SeniorKit does not claim a saving it did not measure: with and without a map are different runs of different tasks, and nothing here fabricates a baseline.
- **Planning.** `/seniorkit:plan` runs `seniorkit context` to find a feature's code before reading files, and falls back to exploring. `/seniorkit:build` is unchanged.

## Consequences

- Most tasks start from a short list of the right files instead of a search of the project. Parallel tasks share one map build per commit, and each task's list is different.
- Graphify is optional. Without it, everything works as before.
- Matching is lexical. A task worded differently from the code (for example "sign in" for `authenticate`) may find nothing, and the agent then explores as before. Type and interface files are reached only through edges, and docs aren't mapped (`--code-only`).
- The map shows the commit a task started from. Changes made by tasks running at the same time aren't in it until they merge.
