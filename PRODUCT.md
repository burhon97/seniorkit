# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Users

Primary: developers who code with Claude Code or OpenAI Codex and want the AI's output to meet a senior engineer's bar: secure, tested, following their stack's conventions. They arrive from GitHub, a recommendation, or a search, usually mid-project, and decide in minutes whether to install.

Secondary: non-developers (founders, makers) who build software through an AI assistant. SeniorKit has a non-developer mode for them; site copy stays plain enough that they can follow the install and first steps.

## Product Purpose

SeniorKit makes AI coding assistants produce senior-level, secure code. A CLI (`seniorkit`) plus a Claude Code plugin and Codex skills detect a project's stack, generate lean rules files (CLAUDE.md, AGENTS.md), a team of senior subagents, and enforcement hooks that block secrets, failing tests, and vulnerable dependencies; `audit` scores security, AI setup, and quality from 0 to 100. The docs site exists so a visitor understands that, installs it in two commands, and finds any usage answer quickly.

Success: a visitor installs and runs `/seniorkit:init` (Claude Code) or `$seniorkit-init` (Codex); a returning user finds the command or check they need without searching GitHub.

## Positioning

Not a prompt pack or a style guide: SeniorKit enforces. Rules are generated from the detected stack (20+ languages and frameworks, plus add-on packs), hooks block bad writes and commits mechanically, every change goes through a diff the user approves, and it runs entirely locally with no account.

## Operating Context

Used from inside Claude Code or Codex (slash commands / `$` skills) and from a terminal (`seniorkit init|update|audit|doctor|optimize`). Workflow commands: init, plan, build, run, audit, optimize, deploy, update, doctor, skills, business, analyse. CI use via SARIF, markdown summaries, and baselines.

## Capabilities and Constraints

- Free and open source, Apache 2.0. No accounts, sign-up, server, telemetry, or uploads; code and reports never leave the machine.
- Install: `curl -fsSL https://burhon97.github.io/seniorkit/install.sh | sh` or `go install github.com/burhon97/seniorkit/cli/cmd/seniorkit@latest`, then `seniorkit setup`.
- The docs site is static (React + Vite, `frontend/`), deployed to GitHub Pages under `/seniorkit/`. It renders the repository's own Markdown (`docs/*.md`, `plugin/README.md`) at build time; docs content is edited in Markdown, not in the site.
- Strict CSP (no inline script or style, no third-party origins, Trusted Types); assets must be self-hosted.
- Status: v0.1.0 being prepared; no release tagged yet.

## Brand Commitments

Name: SeniorKit (CLI: `seniorkit`). Logo: rank chevrons (an ink rounded square with three upward chevrons, the top one green #2fbf7a), in `frontend/src/shared/ui/icons.tsx` (MarkIcon) and `frontend/public/favicon.svg`. Voice: plain, concrete, short sentences; states what happens and what it never does; no hype.

## Evidence on Hand

Facts from the repository only: 20+ supported stacks and add-on packs (README), 187 audit checks (CHANGELOG; docs/checks.md), Apache 2.0 license, the command list in plugin/README.md. There are no testimonials, user counts, GitHub stars, customers, or press: never fabricate them.

## Product Principles

1. Enforce, don't suggest: show the mechanism (hooks, diffs, scores), not adjectives.
2. The user approves every change; nothing leaves their machine.
3. Developers first, never developers only: plain words beat jargon.
4. One source of truth: the docs are the repository's Markdown.

## Accessibility & Inclusion

WCAG 2.2 AA: axe-clean in light and dark themes (enforced by e2e), keyboard reachable, visible focus, reduced-motion respected.
