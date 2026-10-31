# ADR-0011: Python pack

- Status: accepted
- Date: 2026-10-31

## Context

Python is the largest stack SeniorKit did not cover (Sprint 8). ADR-0002 promised that a new stack is a pack, not a core change. Python tests that promise: its manifests are TOML or pip requirements files rather than JSON or `go.mod`, it has several package managers that run tools differently, and its checks are patterns, because there is no Python parser in a static Go binary.

## Decision

- **Parsers, not branches.** The scanner reads `pyproject.toml` (PEP 621 dependencies and optional dependencies, PEP 735 dependency groups, Poetry, and uv sections), `Pipfile`, and `requirements*.txt` at a package root into `Manifests.Python`. Names are normalized by PEP 503, so `PyYAML`, `pyyaml`, and `Py_YAML` mean the same distribution. TOML is parsed with `github.com/BurntSushi/toml` (no dependencies of its own). A malformed manifest is an error naming the file, as for `package.json`.
- **Generic extension points.** A pack can use three new things, none of them Python-only in name or behaviour:
  - the condition `py_require`;
  - `manifest_dep.python`;
  - `ignore_comments` on regex checks, which skips lines that hold only a comment.
  The template helper `py` runs a tool in the project environment (`uv run`, `poetry run`, `pdm run`, `pipenv run`, else `python -m`), like `run` does for package scripts. `run` now ignores Python package managers, so a monorepo with both stacks gets the right command from each.
- **Core checks learn Python data, not Python logic.**
  - Source and test files: `*.py`, `test_*.py`, `*_test.py`, `conftest.py`.
  - Environment reads: `os.environ`, `os.getenv`.
  - Lockfiles: `uv.lock`, `poetry.lock`, `pdm.lock`, `Pipfile.lock`, or requirements files in which every entry is pinned with `==` (pip-tools output).
  - CORS settings: FastAPI and django-cors-headers.
  - JWT patterns: a literal key in `jwt.encode`, `verify_signature: False`, and the `none` algorithm.
- **Workspaces.** `pyproject.toml` marks a package like `package.json` and `go.mod` do, and uv's `[tool.uv.workspace]` `members` and `exclude` declare packages (ADR-0009).
- **Package managers.** uv, Poetry, PDM, Pipenv, and pip are facets; when several show, commands prefer uv, then Poetry, PDM, and Pipenv. Dependency audits run `pip-audit` through the manager. pip-audit reports no severity, so any known vulnerability blocks the commit, as govulncheck does.
- **Checks.** 16 pattern and manifest checks: SQL, shell, deserialization, YAML, eval, TLS, Django and Flask settings, password hashing, random tokens, unescaped HTML, `mktemp`, unmaintained crypto libraries, and no linter. Patterns that guess at intent (SQL injection, `random` for tokens, password hashing, unescaped HTML) have a confidence below 1. Django settings checks read only settings modules, so a test that sets `DEBUG = True` is not reported.

## Consequences

- The core gained no `if python` branches: detection, rules, hooks, and checks are all in `packs/python/pack.yaml`. The scanner and the three extension points are reusable by a later pack (for example Ruby with a TOML or YAML manifest).
- A hardcoded Django `SECRET_KEY` is reported twice, by the cross-stack secret scanner and by `python.django-secret-key`. Each gives its own fix, so both stay.
- Patterns miss a query that is built on one line and executed on another, and a multi-line `subprocess.run(..., shell=True)`. Type-aware or AST analysis is left for later (v0.3 backlog).
- Docstrings are not comments, so a docstring that quotes `eval(` is reported. The `seniorkit-ignore` comment suppresses it.
