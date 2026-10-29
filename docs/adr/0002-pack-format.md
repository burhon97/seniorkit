# ADR-0002: Declarative stack packs

- Status: accepted (2026-10-29, S1-T2)
- Date: 2026-10-29

## Context

The MVP supports two stacks (TypeScript and Go), and adding a stack must not
require changes to the core. Detection, rules, generated files, hooks, and audit
checks all vary by stack.

## Decision

A pack is a directory under `/packs/<id>/` that contains:

- `pack.yaml`, validated against `packs/schema/pack.schema.json`:
  - `schema: 1`, `id` (matches the directory name), `version`, `name`
  - `detect.applies`: the pack applies when any condition matches.
  - `detect.facets`: `facet` + `value` + `any` conditions. A rule without a value uses one
    `json_keys` condition and emits each key as a value (e.g. package.json scripts).
  - Condition types: `file_exists`, `glob` (`**` spans directories), `json_path` (dotted path),
    `json_keys`, `gomod_require` (direct requires only; matches module path prefixes), and
    `content_regex` (RE2, at most 64 KB per file and 500 files).
  - `rules` (at most 40): `id` (prefixed with the pack id), `section` (stack, commands,
    architecture, security, testing), `level` (must, should, never, info), `text` (at most 240
    chars and 2 lines; a Go `text/template` with `run`, `facet`, and `has` helpers), `when` (a
    facet expression such as `framework == "next" && orm in ["prisma"]`), and `targets` (both,
    claude, agents).
  - `checks` (S3): declarative audit checks.
- `templates/` (S2): templates for `.claude/` agents, skills, and hooks. The layout of
  `CLAUDE.md` and `AGENTS.md` is core, not per pack, because several packs can apply to one repo.

Core code provides the rule *types*. Packs provide only data. Checks that need
real parsing (Go AST) live in the CLI and are referenced by ID.

## Consequences

- New stacks are data-only changes, reviewed like content.
- Rules render in pack declaration order within each section, so authors put the most important rule first.
- A `when` that references a facet no pack declares is a load error, so typos cannot silently disable a rule.
- The rule types are a stable public format. Changing them needs a schema version bump.
- Regex-based checks are less precise than AST checks. Confidence values and the
  false-positive budget compensate (see SPRINT_PLAN.md §6).
