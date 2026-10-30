# Pinned Claude Code formats

JSON Schemas for the parts of Claude Code's file formats that SeniorKit generates, pinned against
Claude Code 2.1.314 (agent and skill frontmatter, hook entries in `.claude/settings.json`). The
generate tests validate every golden file against them, so a template change cannot ship a field
Claude Code ignores or rejects. When Claude Code changes a format, update the schema here first,
then the templates.

`claude plugin validate --strict <dir>` checks skills too but does not reject an agent without a
`name`, which is why these exist.
