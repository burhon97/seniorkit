# Writing a stack pack

A pack teaches SeniorKit one stack: how to detect it, which rules go into `CLAUDE.md` and `AGENTS.md`, which hooks to generate, which agents the team needs, and which audit checks to run. A pack is data only. Adding a stack never changes core code (see [ADR-0002](adr/0002-pack-format.md)).

The shipped packs, [`packs/go`](../packs/go/pack.yaml), [`packs/typescript`](../packs/typescript/pack.yaml), [`packs/python`](../packs/python/pack.yaml), [`packs/java`](../packs/java/pack.yaml), [`packs/c`](../packs/c/pack.yaml), [`packs/cpp`](../packs/cpp/pack.yaml), [`packs/csharp`](../packs/csharp/pack.yaml), and [`packs/rust`](../packs/rust/pack.yaml), are the best reference. The Java, C, C++, C#, and Rust packs are data only: they detect dependencies with `content_regex` on build files (`pom.xml`, `build.gradle*`, `CMakeLists.txt`, `Makefile`, `*.csproj`, `Cargo.toml`) and sources, and the C and C++ packs pick their commands with `when` conditions instead of a template helper (the C++ pack also uses `language != "c"` so a mixed project runs each command once). `packs/schema/pack.schema.json` is the authoritative format, and the loader reports the file and field of every violation.

Packs ship no agents: SeniorKit writes one built-in agent per team member, and better agents and skills come from the web (see [the agent team](agent-team.md)). A pack may carry fallback skills for when the web has nothing better (`skills:` in `pack.yaml`, with each skill's files in `skills/<name>/`, including its `LICENSE` and a `SOURCE.txt` that names the source and commit): `core` lists the agent kinds that preload a skill, `on_demand` the kinds that load it when a task touches its topic, `side` limits it to one side, and `when` to a facet condition. They are installed only when the user chooses them (`--bundled-skills`). Bundle only skills you read in full. Every project gets the engineering standard in `CLAUDE.md` and `AGENTS.md`; a pack adds only what is specific to its stack, so do not repeat general principles in its rules. Code in a language without a dedicated pack is covered by the [`generic`](../packs/generic/pack.yaml) add-on. When you add a pack for one of its languages, remove that language from `generic` in the same change.

## Layout

```text
packs/<id>/
└── pack.yaml               # detection, rules, verify commands, dependency audits, sides, checks
```

Then add `all:<id>` to the `//go:embed` line in [`packs/embed.go`](../packs/embed.go). That is the only code change, and it is one word.

## `pack.yaml` sections

### Header

```yaml
schema: 1          # format version
id: python         # matches the directory name; prefixes every rule and check id
version: 0.1.0     # bump on every content change (the state file records it)
name: Python
```

### `detect`: when the pack applies, and the facets it reports

`applies` lists conditions; the pack is used when any of them matches. Each entry in `facets` sets `facet` to `value` when any of its `any` conditions matches. Every facet carries its evidence (the files that matched), which `seniorkit init --json` prints.

```yaml
detect:
  applies:
    - file_exists: pyproject.toml
  facets:
    - facet: framework
      value: fastapi
      any:
        - content_regex: { files: "pyproject.toml", pattern: "(?m)^\\s*\"?fastapi" }
```

`unless` (optional) lists conditions that keep the pack off even when `applies` matches, e.g. the Kotlin and Swift packs skip a Flutter app, whose `android/` and `ios/` folders are generated hosts:

```yaml
  unless:
    - content_regex: { files: "pubspec.yaml", pattern: '(?m)^\s+sdk:\s*flutter\b' }
```

Condition types:

| Type | Matches when |
|---|---|
| `file_exists: path` | the file exists |
| `config_file: path` | the file exists; in a monorepo package, also at the repository root (use it for tool config that is looked up in parent directories, like `.golangci.yml`) |
| `glob: pattern` | any file matches (`**` spans directories) |
| `json_path: { file, path }` | the dotted path exists in the JSON file |
| `json_keys: { file, path }` | used without `value`: emits every key under the path as a value (e.g. `package.json` scripts) |
| `gomod_require: module` | `go.mod` directly requires a module with this path prefix |
| `py_require: name` | the Python package depends on the distribution, in any spelling (PEP 503): `pyproject.toml` (`[project]`, dependency groups, Poetry, uv), `Pipfile`, or `requirements*.txt` |
| `content_regex: { files, pattern }` | an RE2 pattern matches; at most 64 KB per file and 500 files are read |

Detection never runs code from the project and never follows symlinks out of it.

### `rules`: what goes into `CLAUDE.md` and `AGENTS.md`

```yaml
rules:
  - id: python.security.sql
    section: security        # stack, commands, architecture, security, testing
    level: never             # must, should, never, info
    text: "Build SQL with f-strings or `%` formatting; use bound parameters."
    when: 'db_access in ["sqlalchemy", "psycopg"]'
    targets: both            # both (default), claude, agents
```

- At most 80 rules per pack, each at most 240 characters and 2 lines. A pack that covers several frameworks needs one rule per framework-specific instruction, but each project renders only the rules whose `when` matches; the golden test keeps every generated file under the 150-line budget, because a long `CLAUDE.md` makes the model worse.
- Every rule must be concrete and checkable. "Write clean code" is rejected in review; "Wrap errors with `%w` and context" is accepted.
- Rules render in declaration order within a section. Put the most important rule first.
- `text` is a Go template with these helpers: `facet "name"` (the joined values), `has "name" "value"`, `run "script"` (the project's command for a package script, using the detected JavaScript package manager), `py "tool args"` (a Python tool run in the project environment: `uv run`, `poetry run`, `pdm run`, `pipenv run`, or `python -m`), and `jvm "maven args" "gradle args"` (a Java build goal with the detected tool, through `./mvnw` or `./gradlew` when the wrapper is committed, else `mvn` or `gradle`; it reads the `build` and `wrapper` facets).
- A rule with id `<pack>.commands.verify` whose text points at the commands "above" renders only when another `commands` rule of the same pack does, so a project with no test, lint, or build command is not told to run the commands above.
- `when` is a facet expression: `orm`, `!orm`, `framework == "next"`, `framework != "next"`, `orm in ["prisma", "drizzle"]`, combined with `&&`, `||`, and parentheses. Referencing a facet that no pack declares is a load error, so a typo cannot silently disable a rule.

### `verify` and `dep_audit`: what the hooks run

`verify` lists the commands the `pre-commit` hook runs before a commit (at most 8). `run` is split on spaces and executed without a shell; a command starting with `./` (such as `./mvnw`) runs from the package directory. `dep_audit` lists the dependency audits the `dep-audit` hook runs when a commit touches one of `files`; `format` is `govulncheck`, `npm-audit`, `pip-audit`, or `composer-audit` (their JSON output; npm and Composer block on high and critical advisories, and on unrated ones for Composer; pip-audit gives no severity, so any reported vulnerability blocks).

```yaml
verify:
  - name: test
    run: "pytest -q"
    when: 'test == "pytest"'
```

### Add-on packs

`addon: true` marks a pack for code that lives inside other projects (shell scripts, SQL, GraphQL). It has no `roles` and stays out of the sides' stack names. It applies next to the project's main pack, or alone (a repository of scripts gets a general `developer` and `code-reviewer` in its team). In a monorepo, an add-on makes the root a workspace only when it matches files outside every package: `api/migrations/*.sql` belongs to `api/`. Files under `.github/` never do. Add-ons load after the stack packs, so their rules follow the language's in `CLAUDE.md`.

A `verify` step can take `args`, globs whose matching files the hook appends to the command (linters such as `shellcheck` take files, and there is no shell to expand a glob); the step is skipped when nothing matches.

```yaml
verify:
  - name: shellcheck
    run: "shellcheck --severity=warning"
    args: ["**/*.sh", "**/*.bash"]
```

### `roles`: the project's sides

`roles` maps each side the pack provides (`frontend`, `backend`, `mobile`, `smart-contract`) to a facet expression (empty = always). Each detected side adds a `<side>-dev` and a `<side>-reviewer` to the team (`team` in `seniorkit init --json`); the security reviewer and test writer cover the whole project.

```yaml
roles:
  backend: 'framework in ["spring-boot", "ktor"]'
  mobile: 'framework == "android"'
```

### `runs`: does the project run as an app

The QA engineer tests the running app, so it joins the team only when a detected pack's `runs` condition holds (empty = always). Omit `runs` for packs whose projects never run as an app or API (scripts, schemas, libraries).

```yaml
runs: 'framework'          # any detected web framework
```

### `checks`: audit checks

Each check has exactly one detector. At most 40 per pack.

```yaml
checks:
  - id: python.debug-true
    category: security          # security, ai_setup, quality
    severity: high              # critical, high, medium, low
    confidence: 0.9             # optional, default 1; lower it for heuristics
    title: Django runs with DEBUG = True
    fix: "Read DEBUG from the environment and default it to False."
    regex: { files: ["**/settings.py"], pattern: "(?m)^DEBUG\\s*=\\s*True" }
```

| Detector | One finding when |
|---|---|
| `regex: { files, pattern, exclude?, unless?, tests?, ignore_comments? }` | per match; `unless` skips files that also match it, `tests: true` includes test files and `#[cfg(test)]` items in Rust files, `ignore_comments: true` skips lines that hold only a comment (`#`, `//`, `/*`, `*`; this includes Rust attributes such as `#[derive(...)]`, so leave it off when the match starts at one). The pattern runs over the whole file, so use `(?m)` for `^` and `$` per line, and `[ \t]*` rather than `\s*` after `^` (`\s` crosses blank lines). A group named `at` sets the reported line: `[;{}]\n(?P<at>[ \t]*\w+\.call\()` requires the line before to end a statement and reports the call's line |
| `absent_regex: { files, pattern }` | no matching file contains the pattern |
| `absent_file: [paths]` | none of the files exist |
| `json_path_missing: { file, path }` | the dotted path is missing from the JSON file |
| `manifest_dep: { npm?: [...], go?: [...], python?: [...] }` | the project depends on a listed package |

Mark a new check `experimental: true` until it has run on real projects: it is reported but does not affect the score. Checks that need real parsing (like the Go AST checks) are built into the CLI and documented in [checks.md](checks.md).

## Tests a pack must pass

1. **Fixtures.** Add a clean and a vulnerable project under `testdata/fixtures/` (`<stack>-clean`, `<stack>-vuln`). Each needs an `EXPECTED.yaml` that lists every facet and, for the vulnerable one, every planted finding (check, file, line). Fake secrets in fixtures must be allowlisted in `.gitleaks.toml`.
2. **Golden files.** `cd cli && go test ./internal/generate ./test/e2e -update` writes the generated config for the new fixtures; review it like code.
3. **Check catalog.** `cd cli && go test ./internal/audit/project -update` regenerates [checks.md](checks.md).
4. **The MVP gate.** `make verify-mvp` must stay green: correct facets, 100% recall on planted issues, no medium-or-above finding on the clean fixture, a clean score of at least 90 after `init`, and the size budgets.

## Review checklist

- [ ] Every rule is concrete and testable, and the pack has 40 rules or fewer.
- [ ] The generated `CLAUDE.md` for the clean fixture is at most 120 lines.
- [ ] Every check has a firing and a non-firing fixture case, a fix that says what to do, and a confidence below 1 if it is a heuristic.
- [ ] No check or rule needs network access or runs project code.
- [ ] `version` is bumped.
