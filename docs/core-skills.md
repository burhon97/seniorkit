# Core skills: the universal engineering layer

SeniorKit's generated config has three layers. Each is loaded only where it is needed:

| Layer | Where it lives | What it holds | When the model sees it |
|---|---|---|---|
| Engineering standard | `engineering` block in `CLAUDE.md` / `AGENTS.md` ([render.go](../cli/internal/render/render.go)) | Five rules every session and subagent follows | Always (5 lines) |
| Core skills | [`cli/internal/render/skills/`](../cli/internal/render/skills/) | Stack-independent workflow and judgment | Their one-line descriptions are always visible. An agent loads the full text when its task matches |
| Stack and add-on packs | [`packs/<id>/`](../packs/) | Rules, commands, skills, and checks for one language, framework, or tool | Only in projects where the pack is detected |

Roles come from the agents (`<side>-dev`, `<side>-reviewer`, security reviewer, test writer, and a QA engineer when there is an app to run), so the universal layer never repeats stack facts and the packs never repeat general principles. A stack skill may build on a core skill. A core skill never assumes a stack, and a test ([core_test.go](../cli/internal/render/core_test.go)) rejects ecosystem-specific commands in it.

## The skills

| Skill | Preloaded by | Purpose |
|---|---|---|
| `senior-engineering` | dev, reviewer, test | A workflow sized to the task (understand, investigate, plan, implement, verify, report). Principles with when *not* to apply them. Scope control, handling risky requests, and honesty about verification |
| `root-cause-debugging` | dev, test | Observe, locate, hypothesize, fix with a failing test first. Stop signs such as three failed fixes |
| `design-decisions` | dev, reviewer | Architecture proportional to the problem (modular monolith by default), dependencies, data and migrations, timeouts, retries, idempotency, production readiness, recording hard-to-reverse choices |
| `stack-discovery` | dev, test, QA | Find each package's real stack, versions, and commands from manifests, lock files, and CI. Verify unfamiliar APIs against the installed version. Record confirmed facts outside the markers so later sessions skip the analysis |
| `code-review-standard` | reviewer, security | Order of attention, the Critical/High/Medium/Low/Info scale, the evidence a finding needs, and the approval bar |

## Changing a core skill

- Keep it under 80 lines (the asset budget) with `name` equal to the folder id and a description that says when to use it. `core_test.go` checks this.
- Every core skill is generated into every project, and its description costs context in every session. Add a new one only for a competency that every stack needs and that no existing skill covers. Otherwise improve an existing skill or put the advice in a pack.
- After a change, run `cd cli && go test ./internal/generate ./test/e2e -update` and review the golden diffs like code.

## Languages without a dedicated pack

The [`generic`](../packs/generic/pack.yaml) add-on pack detects code in languages that have no dedicated pack yet, alone or inside a polyglot repository. It adds only what a manifest makes certain: the language, a few frameworks, the obvious commands, and language-specific security rules. The agents use `stack-discovery` for the rest. For Rails and Phoenix it also ships a QA skill, so those apps get a QA engineer that knows how to start and test them. It runs no commands at commit time, because a guessed command could block every commit. A dedicated pack replaces it for a language: remove that language from `generic` in the same change.

## Sources

The core skills are SeniorKit's own synthesis, written for this toolkit. These sources were read and informed them:

- Jesse Vincent, [superpowers](https://github.com/obra/superpowers) (MIT License, Copyright (c) 2025 Jesse Vincent): the `systematic-debugging` and `verification-before-completion` skills (root cause before fixes, one hypothesis at a time, stopping after repeated failed fixes, evidence before completion claims) and `receiving-code-review` (verify feedback before acting on it).
- Google, [Engineering Practices: code review](https://google.github.io/eng-practices/review/) ("The Standard of Code Review", "What to look for in a code review"): approve changes that improve code health even when they are not perfect, design first, technical facts over opinions, and "Nit" for optional polish.
- Anthropic, [skills](https://github.com/anthropics/skills): the `SKILL.md` structure (a `name` plus a `description` that says what the skill does and when to use it).
