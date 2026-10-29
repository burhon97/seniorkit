#!/usr/bin/env bash
# PreToolUse guard for the Go subagents (golang-backend-dev, golang-code-reviewer).
# Blocks destructive, history-rewriting, outward-facing, and global-install
# shell commands. Exit 2 = block; stderr is shown to the agent.
set -euo pipefail

cmd=$(jq -r '.tool_input.command // empty')
[ -z "$cmd" ] && exit 0

# A command name only counts at command position: start of input, after a
# separator, subshell, quote, or a prefix such as env/xargs/time/nohup.
CP='(^|[;&|(`"'"'"'{]|\$\(|\b(env|xargs|time|nohup|exec|command|nice)[[:space:]]+)[[:space:]]*([A-Za-z_][A-Za-z0-9_]*=[^[:space:]]*[[:space:]]+)*'
# End of a command word.
END='([^a-zA-Z0-9_.-]|$)'
# Global git options that may precede the subcommand.
GITOPTS='([[:space:]]+(-C|-c)[[:space:]]+[^[:space:]]+|[[:space:]]+--?[a-zA-Z-]+(=[^[:space:]]+)?)*'

block() {
  echo "Blocked by Go agent guard: $1. Ask the user to run it or to authorize it explicitly." >&2
  exit 2
}

has() { printf '%s' "$cmd" | grep -qiE -- "$1"; }
run() { has "${CP}($1)${END}${2:-}"; }
git_sub() { has "${CP}git${GITOPTS}[[:space:]]+($1)${END}${2:-}"; }

# Git: anything that commits, publishes, rewrites history, or discards work.
git_sub 'commit|push|stash|reset|restore|checkout|switch|clean|rebase|merge|cherry-pick|revert|am|tag|filter-branch|filter-repo|update-ref|gc|prune|worktree|submodule|pull' \
  && block "git operation that changes history, the index, or the working tree"
git_sub 'branch' '.*(-[dDmMcCf]\b|--delete|--move|--copy|--force)' && block "git branch mutation"
git_sub 'config' '.*--(global|system)' && block "global git config change"
git_sub 'reflog' '.*(expire|delete)' && block "git reflog mutation"

# GitHub CLI: read-only subcommands only.
if run 'gh'; then
  has "${CP}gh[[:space:]]+(pr|issue|run|repo|release)[[:space:]]+(view|list|diff|checks|status)${END}" \
    || block "gh command that is not read-only"
fi

# Recursive deletion, privilege escalation, disk-level and recursive permission changes.
run 'rm' '(.*[[:space:]])?(-[a-zA-Z]*[rR][a-zA-Z]*|--recursive)([[:space:]]|$)' && block "recursive delete"
run 'sudo|doas|su' && block "privilege escalation"
run 'mkfs[.a-z0-9]*|dd|shred|diskutil' && block "disk-level destructive command"
run 'chmod|chown' '(.*[[:space:]])?-[a-zA-Z]*R' && block "recursive permission change"

# Global tool installs and system configuration.
run 'go' '[[:space:]]*install([[:space:]]|$)' && block "global Go tool install"
run 'go' '[[:space:]]*clean[[:space:]].*-(modcache|cache)' && block "global Go cache wipe"
run 'brew|apt|apt-get|yum|dnf|port|apk' '[[:space:]]*(install|uninstall|remove|upgrade|reinstall)' && block "system package change"
run 'npm|pnpm|yarn' '.*(-g\b|--global|global[[:space:]]+add)' && block "global package install"
run 'pip|pip3|pipx|uv' '[[:space:]]*(install|tool[[:space:]]+install)' && block "Python package install"
has '\b(curl|wget)\b.*\|[[:space:]]*(sudo[[:space:]]+)?(ba|z|da)?sh\b' && block "piping remote content to a shell"

# Databases, migrations, and infrastructure: never touched without authorization.
run 'psql|pg_dump|pg_restore|dropdb|createdb|mysql|mysqldump|mariadb|sqlite3|mongosh|mongo|redis-cli|cqlsh|clickhouse-client|cockroach' \
  && block "direct database client"
run 'migrate|goose|atlas|dbmate|tern|sql-migrate|flyway|liquibase' && block "database migration tool"
run 'kubectl|helm|terraform|tofu|pulumi|aws|gcloud|az|flyctl|heroku|doctl|ansible|ansible-playbook' \
  && block "infrastructure or cloud command"
run 'docker|podman' '[[:space:]]*(rm|rmi|push|kill|stop|prune|system|volume|network|login)([[:space:]]|$)' \
  && block "destructive or publishing container command"
run 'docker-compose' '.*\bdown\b' && block "container teardown"
has "${CP}docker[[:space:]]+compose[[:space:]].*\bdown\b" && block "container teardown"

exit 0
