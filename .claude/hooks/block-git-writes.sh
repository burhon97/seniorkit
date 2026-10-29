#!/usr/bin/env bash
# PreToolUse hook for the react-frontend-dev and react-code-reviewer subagents.
# Blocks commits, pushes, stashes, PR creation, and destructive working-tree git operations.
# Exit 2 = block the tool call and return stderr to the agent.

cmd=$(jq -r '.tool_input.command // empty')
[ -z "$cmd" ] && exit 0

# Normalize whitespace so "git   commit" can't slip through.
norm=$(printf '%s' "$cmd" | tr -s '[:space:]' ' ')

blocked='(^|[;&|( ]|\$\()(git( -[cC] [^ ]+)* (commit|push|stash|reset --hard|clean|checkout --|restore|rebase|merge|cherry-pick|revert|am|branch -[dD]|tag)([ ;&|)]|$)|gh (pr|release) (create|merge|edit|close|comment|review)|gh api [^;|&]*(-X|--method) ?(POST|PUT|PATCH|DELETE))'

if printf '%s' "$norm" | grep -Eq "$blocked"; then
  echo "Blocked by agent policy: commits, pushes, stashes, PRs and destructive git operations are not allowed. Leave changes in the working tree and report them to the user." >&2
  exit 2
fi
exit 0
