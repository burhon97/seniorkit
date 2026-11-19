---
name: shell-scripting
description: Write and review safe, robust Bash and POSIX shell scripts{{if has "shell" "zsh"}} (and Zsh){{end}} - strict mode, quoting, arrays, traps and cleanup, safe downloads, and ShellCheck. Use when adding or changing a build, deploy, install, CI, or helper script, or reviewing one.
---

# Shell scripting

Find the closest existing script and mirror its style, helpers, and logging. A script that fails silently or deletes the wrong directory is a bug, however short it is.

## Start every Bash script like this

```bash
#!/usr/bin/env bash
set -euo pipefail
IFS=$'\n\t'

main() {
  local target=${1:?usage: deploy.sh <target>}
  ...
}

main "$@"
```

`#!/bin/sh` scripts stay POSIX: no arrays, `[[ ]]`, `local`, or `$'...'`. Prefer Bash for anything non-trivial, and a real language once a script needs data structures or passes ~200 lines.

## Rules

1. **Quote every expansion:** `"$var"`, `"${arr[@]}"`, `"$(cmd)"`. Unquoted variables split on spaces and expand globs.
2. **Arrays for argument lists**, never strings: `args=(--region "$region"); aws "${args[@]}"`. No `eval`.
3. **Fail loudly:** `set -euo pipefail`; check commands whose failure is expected (`if ! grep -q x file; then ...`); exit with a message on stderr (`echo "error: ..." >&2; exit 1`).
4. **Guard destructive commands:** `rm -rf -- "${BUILD_DIR:?}/"`; never `rm -rf "$DIR/"` on a variable that may be empty; `cd dir || exit`.
5. **Temporary files** with `mktemp` (`tmp=$(mktemp -d)`) and cleanup in `trap 'rm -rf -- "$tmp"' EXIT`.
6. **Downloads:** `curl -fsSL --proto '=https' --tlsv1.2 -o file URL`, verify a pinned checksum (`sha256sum -c`), then run; never `curl | sh`, `-k`, or `--no-check-certificate`.
7. **Secrets** come from the environment; never echo them, put them in command arguments (visible in `ps`), or run `set -x` around them.
8. **Portability:** check tools exist (`command -v jq >/dev/null || { echo "jq is required" >&2; exit 1; }`); do not assume GNU flags on macOS (`sed -i ''` vs `sed -i`).
9. **Readability:** functions with `local` variables, `[[ ]]` for tests, `$(...)` not backticks, `readonly` constants, and a usage message for `-h`.
{{- if has "shell" "zsh"}}
10. **Zsh:** use `emulate -L zsh` and `setopt err_return pipe_fail no_unset` in functions; quote parameter expansions in Zsh-specific code too; ShellCheck does not read Zsh, so keep Zsh-only syntax out of `.sh` files.
{{- end}}

## Check

```sh
bash -n path/to/script.sh
shellcheck path/to/script.sh
{{- if has "format" "shfmt"}}
shfmt -d path/to/script.sh
{{- end}}
{{- if has "test" "bats"}}
bats -r test
{{- end}}
```

Fix every ShellCheck warning, or disable one line with `# shellcheck disable=SC2086` and a reason. Run the script once with a bad argument and once with a missing tool to see that it fails clearly.
