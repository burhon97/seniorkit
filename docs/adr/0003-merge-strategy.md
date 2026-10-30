# ADR-0003: Managed blocks with content hashes

- Status: accepted
- Date: 2026-10-29

## Context

`init` and `update` write into files users also edit (`CLAUDE.md`, `AGENTS.md`). SeniorKit
must never silently overwrite user content. It must still refresh its own content as the
project changes, and it must work when the user has already written their own config.

## Decision

- **Managed blocks.** SeniorKit owns only the text between HTML-comment markers, one block per section:
  ```
  <!-- seniorkit:begin id=security hash=10ef27c715c9 -->
  ...
  <!-- seniorkit:end id=security -->
  ```
  Everything outside markers is user text and is never modified. The single blank line
  before a begin marker belongs to the block, so removing a block leaves no stray blank lines.
- **Hand-edit detection.** `hash` is the first 12 hex digits of the SHA-256 of the block body
  as written, with `\n` line endings. If the body no longer matches, the user edited it: the
  block is a **conflict** and is kept as is. `--reset-block FILE:ID` opts into overwriting it.
- **Deletion is a choice.** `.seniorkit/state.json` records the block ids written to each file.
  A recorded block that is missing from the file was deleted on purpose and is not re-created.
  The state file is meant to be committed.
- **Placement.** A new block is inserted after the nearest preceding block in canonical section
  order. If there is none, it is appended after all existing content. A file without markers
  therefore keeps its content on top. The one byte SeniorKit may add to user text is a final
  newline when the file lacks one, because a marker must start on its own line (found by
  fuzzing in S6; `FuzzMerge` and `TestAppendEndsUnterminatedLastLine` pin it).
- **Strict parsing.** Malformed, nested, duplicate, or unterminated markers abort the run for
  that file and write nothing. Guessing could destroy user text.
- **Safe writes.** Every change is shown as a unified diff first. Writes need a per-file
  confirmation on a terminal, or `--yes`. Without a terminal and without `--yes`, nothing is
  written and the exit code is 3. Writes are atomic (temp file + rename). A symlinked target
  (e.g. `CLAUDE.md -> AGENTS.md`) is skipped, because a rename would replace the link.
- **Line endings.** CRLF files stay CRLF.

## Consequences

- SC6 (idempotence) and SC7 (user text byte-identical) are enforced by a property test over
  200 random documents (`cli/internal/merge`) and by e2e tests against the built binary.
- Users cannot fine-tune a single rule inside a managed block without taking ownership of the
  whole block (it becomes a conflict). Custom rules belong outside the markers.
- Markers are visible in the files. They are HTML comments, so rendered Markdown hides them.
