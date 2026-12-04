# The agent team

SeniorKit decides which agents a project needs and writes a built-in senior agent for each one, so the team works offline and without anything from the web. `/seniorkit:init` (or `/seniorkit:skills` later) then looks on the web for clearly better agents and for the skills each member needs, reviews every file, and installs only what the user approves. SeniorKit installs no skills by itself: skills come from that search. For Go and TypeScript frontends it carries a reviewed fallback set inside the CLI, used for a topic only when the web has nothing better, or for everything when there is no web search (`seniorkit init --bundled-skills all`).

| Layer | Where it lives | What it holds |
|---|---|---|
| Engineering standard | `engineering` block in `CLAUDE.md` / `AGENTS.md` ([render.go](../cli/internal/render/render.go)) | Rules every session and every agent follows, including that this file and the user win over an agent's own instructions |
| Stack and add-on packs | [`packs/<id>/pack.yaml`](../packs/) | Rules, commands, hooks, audit checks, and which sides and QA the team needs, for one language, framework, or tool |
| Built-in agents | `.claude/agents/<member>.md` (Codex: `.codex/agents/<member>.toml`), from [render/agents](../cli/internal/render/agents/) | A senior/staff dev, reviewer, security reviewer, test writer, or QA engineer for the project's stack and folders; kept current by `seniorkit update`. Each has `model: inherit`, so it runs on any model (the session's, or the one `seniorkit run` picks for the task), and preloads its own skills once they are installed |
| Fallback skills | `.claude/skills/<name>/` (Codex: `.agents/skills/<name>/`), from [`packs/<id>/skills/`](../packs/), only when chosen | A reviewed skill set per stack (Go, TypeScript frontends so far), each with its license and source. Not installed by default: `--bundled-skills all`, `none`, or a list of names chooses, and `.seniorkit/state.json` remembers the choice. `bundledSkills` in `init --json` lists the ones that fit the project and which members would load them. A fallback file the user edits is theirs; one no longer chosen is removed |
| From the web | The same agent paths, and `.claude/skills/` (Codex: `.agents/skills/`) | Better agents and the skills each member needs, chosen per project and owned by the user |

## How the team is decided

`seniorkit init --json` (and `update --json`) lists the team in `team`, from the detected packs ([team.go](../cli/internal/render/team.go)):

| Member | When |
|---|---|
| `<side>-dev` and `<side>-reviewer` | For each detected side: `frontend`, `backend`, `mobile`, `smart-contract` (a pack's `roles`) |
| `developer` and `code-reviewer` | When no side is detected (scripts, SQL, a language with generic rules) |
| `security-reviewer`, `test-writer` | Always |
| `qa-engineer` | When a detected pack's `runs` condition holds: the project runs as an app or API |

Each member carries its `stack` (for example "Go (chi)"), in a monorepo its `dirs`, and `agent`: whose agent file it has.

| `agent` | Meaning | What `seniorkit update` does |
|---|---|---|
| `builtin` | SeniorKit's agent, unchanged, plus the user's additions from `.seniorkit/agents/<member>.md` when that file exists | Keeps it current, additions included; `/seniorkit:skills` may replace it with a better one |
| `own` | The user edited or replaced it (for example with one from the web), or wrote it | Leaves it alone and stops tracking it (`yours, left alone`) |
| `none` | The user deleted the built-in one | Leaves it deleted; `seniorkit init --reset-block .claude/agents/<member>.md` restores it |

## How agents and skills are found

[`plugin/commands/skills.md`](../plugin/commands/skills.md), which init runs as part of setup:

1. For each member, list whether a better agent is worth looking for (for `builtin` and `none`; for `own` only when the user asks) and which topics its work needs that no installed skill covers (from the stack, the manifests, and `docs/business.md`).
2. Search the web for agents and skills across Anthropic's repositories, framework vendors, community collections and indexes, other AI tools' rule formats, and engineers' repositories, in at least two rounds: a broad one, then a second one aimed at what the first round missed or found only weakly. Judge by content, not popularity. Without web search, say so: the team keeps the built-in agents and gets no skills.
3. Download candidates to a temporary folder (never into the project), run nothing, and read every file. Reject hidden or harmful instructions (overriding CLAUDE.md, committing or pushing on its own, reading secrets, sending data out, remote scripts, disabled hooks, hidden text) and agents whose `tools` exceed their role. Judge quality for this stack and version, and recommend a web agent only when it is clearly better than the built-in one and keeps what that one gets right (CLAUDE.md first, `docs/business.md`, no commits or pushes, evidence in reports).
4. Compare the candidates for each member and each topic, pick the best one, and recommend it: a web agent or the built-in one, and the skill set the member's role needs (core skills the agent always loads, and on-demand skills for specific topics). Install only what the user approves, with `seniorkit skill add`: the CLI copies the reviewed documents, keeps only the descriptive frontmatter keys of `SKILL.md` (no tool approvals, model, or hooks), leaves out scripts and `evals/` unless asked, refuses a real key, and never overwrites an existing skill; `--remove-lines` leaves out lines the review advised against. A web agent that was picked is installed with `seniorkit agent add --as <member>`: named after the member, `model: inherit`, the member's core skills in `skills:`, and no hooks or other settings from the web. Each member's skills are recorded in `.seniorkit/team.json` (`skills` for core, `onDemand` for the rest); `seniorkit update` then lists the core ones in the built-in agent's frontmatter (`skills:`), so the agent starts with them loaded, names the on-demand ones in its prompt, and the agent stays SeniorKit's.
5. Record every source and commit in an "Agent team" section of CLAUDE.md and AGENTS.md, outside the managed blocks. Running `/seniorkit:skills` again checks those sources for updates and reviews them before updating.

## Additions to a built-in agent

To give a built-in agent the project's own rules without taking it over, write them in `.seniorkit/agents/<member>.md`: plain Markdown, no frontmatter, at most 32 KB. On every `seniorkit init` and `update`, SeniorKit appends the file to that member's agent under "Project additions" (for Codex in Codex's wording: AGENTS.md, `$seniorkit-<name>`), so the agent stays `builtin` and keeps getting SeniorKit's improvements. Deleting the file gives back the plain built-in agent. `seniorkit agent list` shows which members have additions. `/seniorkit:agent update` changes a built-in agent this way, and replaces the agent whole only when the change must delete or rewrite its built-in text, or change its tools. A rule for every agent belongs in CLAUDE.md and AGENTS.md instead.

## Your own agents

`/seniorkit:agent` creates, updates, or removes one agent with the user. A new agent that is not a team member (for example `payments-expert`) is drafted in a temporary folder, shown, and installed with `seniorkit agent add FILE --as <name> --custom`. SeniorKit never changes or removes it on its own, and `seniorkit agent list` shows it as `custom`. Updating a team member's built-in agent makes it the user's (`own`). `seniorkit agent remove <name> --yes` deletes an agent's files. A removed team member stays `none` after `seniorkit update` until `seniorkit init --reset-block .claude/agents/<name>.md`.

When the user deleted a member's agent, the SeniorKit commands do its step in the main session, following CLAUDE.md.

## Upgrading from a version that generated agents

Earlier versions also generated skills. `seniorkit update` stops tracking them and never deletes or rewrites them: they become the user's. Agents generated by earlier versions are updated to the new built-in agents unless the user changed them, in which case they are the user's.

## Languages without a dedicated pack

The [`generic`](../packs/generic/pack.yaml) add-on pack detects code in languages that have no dedicated pack yet, alone or inside a polyglot repository. It adds only what a manifest makes certain: the language, a few frameworks, the obvious commands, and language-specific security rules. Rails and Phoenix count as apps that run, so their team has a QA engineer. It runs no commands at commit time, because a guessed command could block every commit. A dedicated pack replaces it for a language: remove that language from `generic` in the same change.
