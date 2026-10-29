# Vendored skills — provenance

Installed 2026-10-14 by plain copy (no install scripts run). Each skill was read before install: Markdown only, no executable scripts, no remote-instruction fetching. Re-review on update.

| Skill | Source | Commit | Path | License |
|---|---|---|---|---|
| `feature-slicing` | https://github.com/ccheney/robust-skills | `0eea7b060d12` | `skills/feature-slicing` | MIT |
| `vercel-react-best-practices` | https://github.com/vercel-labs/agent-skills | `063bee94c3f4` | `skills/react-best-practices` | MIT |
| `vercel-composition-patterns` | https://github.com/vercel-labs/agent-skills | `063bee94c3f4` | `skills/composition-patterns` | MIT |
| `frontend-security` | https://github.com/schalkneethling/webdev-agent-skills | `85710096f476` | `frontend-security` | MIT |
| `frontend-testing` | https://github.com/schalkneethling/webdev-agent-skills | `85710096f476` | `frontend-testing` | MIT |
| `semantic-html` | https://github.com/schalkneethling/webdev-agent-skills | `85710096f476` | `semantic-html` | MIT |

Consumers: `react-frontend-dev`, `react-code-reviewer` (`.claude/agents/`).

Also rejected (2026-10-14): `tt-a1i/code-review-skill` (25-language catch-all, bundles Python scripts and unrelated `.hive/` agent files, overlaps security/perf skills), `giuseppe-trisciuoglio/developer-kit` react-code-review and ClaudSkills "generic-react-code-reviewer" (registry-only listings, overlap installed skills + agent prompt).

Rejected: `aiko-atami/fsd` (overlaps `feature-slicing`, 848-line monolith, no license file), `vercel-labs/web-design-guidelines` (fetches mutable remote instructions at runtime), `sickn33` XSS scanner / `aj-geddes` xss-prevention (overlap `frontend-security`, aggregator repos). UI/visual design is already covered by the user-level `impeccable` skill.
