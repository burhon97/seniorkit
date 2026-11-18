# ADR-0027: Shell add-on pack, add-on packs, and verify arguments

- Status: accepted
- Date: 2026-11-18

## Context

Shell scripts (Bash, sh, Zsh, PowerShell) live inside projects of every stack: build, deploy, install, and CI scripts. They need rules, checks, and a linter in the hook, but not agents of their own: the backend or frontend developer who changes `scripts/deploy.sh` should know how. ShellCheck, shfmt, and Bats take file names, and the hook runs commands without a shell, so `shellcheck **/*.sh` cannot be written as a verify step.

## Decision

- **Add-on packs.** `addon: true` marks a pack without sides. Its skills may omit `role`; a role-less skill goes to every side's agents of the listed kinds (dev, reviewer, security by default). Sides name only the packs that provide them, in monorepo workspaces too, so a frontend developer is not described as a "TypeScript and Shell scripts" engineer; the whole-project agents still list every pack.
- **Verify arguments.** A verify step's `args` globs are expanded when the hook runs: the matching project files, as the scanner sees them (`.gitignore` and vendored directories excluded), are appended to the command, at most 2,000; the step is skipped when nothing matches.
- **Detection.** `**/*.sh`, `*.bash`, `*.zsh`, `*.ps1`, `*.psm1`, `*.bats`, or a shell shebang in `bin/` or `scripts/`. Facets: `shell` (bash, zsh, powershell), `lint` (shellcheck from `.shellcheckrc` or CI, Makefile, or pre-commit mentions; psscriptanalyzer from its settings file), `format` (shfmt), `test` (bats, pester).
- **Verify.** ShellCheck on every Bash and sh script: `--severity=warning` when the project already uses ShellCheck, `--severity=error` otherwise, so old scripts' style warnings do not block every commit in a project that never ran it. shfmt, Bats, PSScriptAnalyzer, and Pester run when the project has them.
- **Checks (13), tuned on real projects** (nvm, acme.sh, Oh My Zsh, Docker's and Homebrew's install scripts, Dokku, Scoop, posh-git): `rm -rf` on a single-quoted `$VAR/` (which does not expand) is not reported; the ShellCheck setup check is skipped when the project uses ShellCheck. The remaining findings were real: `curl ... | sh` in acme.sh's Dockerfile and Dokku's Makefile, `eval` of configuration values in acme.sh and of built commands in Oh My Zsh, and `irm | iex` in Scoop's installer.
- **Detection skips test fixtures.** `**` patterns in detection skip files under `testdata/`, `fixtures/`, and `__fixtures__/`; SeniorKit's own Kotlin fixtures had made the repository a Kotlin project. A pattern that names such a directory still sees it.
- **Core learns script data:** `.sh`, `.bash`, `.zsh`, `.ps1`, `.psm1`, and `.bats` join the cross-stack source files; `.bats` and `*.Tests.ps1` count as tests; `seniorkit run` allows shellcheck, shfmt, bats, and pwsh; `doctor` can install them.
- **Release gate.** SC27 selects fixtures by the `shell` facet (an add-on has no `language` facet of its own) and requires at least 10 Shell issue types.

## Consequences

- The hook was tested end to end in Docker: on a scripts repository, a clean commit passes; a ShellCheck warning, a shfmt difference, and a failing Bats test each block it; on a PowerShell project, a PSScriptAnalyzer warning and a failing Pester test each block it.
- Per-file checks such as "Bash without `set -e`" use a pattern on the shebang with an `unless` on the same file, since a check cannot ask for a pattern's absence in each file.
- The Microsoft PowerShell image crashed under emulation on the ARM test machine; the .NET SDK image (which ships pwsh for arm64) ran the PowerShell tests.
