#!/usr/bin/env bash
# PostToolUse hook: gofmt a Go file right after Write/Edit touches it.
# gofmt only (not goimports): goimports would drop an import added in one
# edit before the next edit uses it. Never blocks; a parse error from a
# half-finished edit is left for the agent's normal verify step.
set -uo pipefail

file=$(jq -r '.tool_input.file_path // empty')
case "$file" in
  *.go) ;;
  *) exit 0 ;;
esac
[ -f "$file" ] || exit 0

gofmt_bin=$(command -v gofmt || echo "$(go env GOROOT 2>/dev/null)/bin/gofmt")
[ -x "$gofmt_bin" ] || exit 0

"$gofmt_bin" -w "$file" 2>/dev/null
exit 0
