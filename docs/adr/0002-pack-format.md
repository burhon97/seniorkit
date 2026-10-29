# ADR-0002: Declarative stack packs

- Status: proposed (finalized in S1-T2)
- Date: 2026-10-29

## Context

The MVP supports two stacks (TypeScript and Go), and adding a stack must not
require changes to the core. Detection, rules, generated files, hooks, and audit
checks all vary by stack.

## Decision

A pack is a directory under `/packs/<id>/` that contains:

- `pack.yaml`, validated against `packs/schema/pack.schema.json`:
  - `id`, `version`, `name`
  - `detect`: declarative rules (`file_exists`, `glob`, `json_path`, `gomod_require`, `content_regex`) that set *facets*.
  - `rules`: entries in the shared rule model (`id`, `section`, `level`, `text`, `when` facet expression, `targets`).
  - `checks`: declarative audit checks (`regex`, `absent_file`, `json_path`, `manifest_dep`).
- `templates/`: `text/template` files for `CLAUDE.md`, `AGENTS.md`, agents, skills, and hooks.

Core code provides the rule *types*. Packs provide only data. Checks that need
real parsing (Go AST) live in the CLI and are referenced by ID.

## Consequences

- New stacks are data-only changes, reviewed like content.
- The rule types are a stable public format. Changing them needs a schema version bump.
- Regex-based checks are less precise than AST checks. Confidence values and the
  false-positive budget compensate (see SPRINT_PLAN.md §6).
