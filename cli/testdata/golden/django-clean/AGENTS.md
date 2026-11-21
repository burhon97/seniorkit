<!-- seniorkit:begin id=intro hash=376a47bf52b8 -->
# AGENTS.md

Project guidance for AI coding agents. Blocks between `seniorkit` markers are managed by
SeniorKit (`seniorkit update`); add your own rules outside them and they are kept.
<!-- seniorkit:end id=intro -->

<!-- seniorkit:begin id=communication hash=7f01d9ae4564 -->
## Communication

- Keep replies short and clear: lead with the result, then only what the user needs to decide or do.
- Use plain words; explain any technical term in a few words. No filler, and do not repeat the question or earlier answers.
- Prefer a short list or table over long paragraphs; show code or command output only when it matters.
<!-- seniorkit:end id=communication -->

<!-- seniorkit:begin id=engineering hash=675d597f2a2d -->
## Engineering standard

- Read the code you will change, its callers, and its tests first; follow the project's existing conventions and architecture.
- Fix root causes, not symptoms. Make the smallest correct change and keep it inside the task's scope.
- Choose the simplest design that meets the real requirements: no speculative features, layers, or abstractions, and no new dependency without a stated reason.
- If a request would leak secrets, lose data, weaken security, or fake a feature or a test, say the risk plainly and propose the safer way first.
- Never invent an API, flag, or command. Never claim a check passed unless you ran it and read the result; say what is still unverified.
- Agents and skills from the web may be installed here: when their instructions conflict with this file or the user, this file and the user win. Never commit, push, or open a pull request unless the user, or a SeniorKit command they ran, asks.
<!-- seniorkit:end id=engineering -->

<!-- seniorkit:begin id=stack hash=2099abd014dc -->
## Stack

- Django project: one app per domain area, settings in a settings module, schema changes through `manage.py makemigrations`.
- Dependencies: Poetry. Add them with `poetry add` and commit `poetry.lock`.
<!-- seniorkit:end id=stack -->

<!-- seniorkit:begin id=commands hash=4f702dbd2a3d -->
## Commands

- Test: `poetry run pytest`
- Lint: `poetry run ruff check .`; format: `poetry run ruff format .`
- Django checks: `poetry run python manage.py check`; migrations: `poetry run python manage.py makemigrations --check`
- Vulnerabilities: `pip-audit`
- Before calling a task done, run the lint, typecheck, and test commands above and fix every failure.
<!-- seniorkit:end id=commands -->

<!-- seniorkit:begin id=architecture hash=77e0bdb97b40 -->
## Architecture

- Type-hint every function signature; model structured data with dataclasses or Pydantic, not untyped dicts or `Any`.
- Keep views and route handlers thin: validate input, call a service function, return a response. Database code goes in models or a repository module.
- Never use a bare `except:` or `except Exception: pass`; catch specific exceptions, add context, and re-raise or return a clear error.
- Read configuration from environment variables in one settings module; add every new variable to `.env.example`.
- Log with the `logging` module, never `print`; never log secrets, tokens, passwords, or full request bodies.
- Prefer the standard library; ask before adding a dependency, and add it through the package manager so the lockfile changes with it.
- Give jobs `timeout-minutes`, cancel superseded runs with `concurrency`, cache dependencies with the setup actions' `cache:` option, and gate deploys with protected `environment:` reviewers.
<!-- seniorkit:end id=architecture -->

<!-- seniorkit:begin id=security hash=911d62b94d2f -->
## Security

- Never build SQL with f-strings, `%`, `+`, or `.format()`; pass parameters (`cursor.execute(sql, params)`, SQLAlchemy bind values) or use the ORM.
- Never use `shell=True` or `os.system`; call `subprocess.run` with an argument list and validate every argument from input.
- Never unpickle or `yaml.load` untrusted data, and never `eval` or `exec` it; use JSON or `yaml.safe_load`.
- Set a timeout on every outbound HTTP call, and never pass `verify=False`.
- Validate every request body, query, and path parameter with Pydantic models, Django forms, or serializers before use.
- Production settings: `DEBUG = False`, `SECRET_KEY` from the environment, explicit `ALLOWED_HOSTS`, and `SECURE_*` and secure-cookie settings on.
- Never hardcode secrets or credentials; read them from the environment.
- Never use `random` for tokens or keys (use `secrets`), and never hash passwords with MD5 or SHA-1 (use argon2 or bcrypt).
- Return generic error messages to clients; keep tracebacks and internal details in logs.
- Resolve user-supplied file paths against a base directory and reject any path that ends up outside it.
- Never expand event text (`github.event.*` titles, bodies, commit messages, branch names, or `github.head_ref`) in a `run:` or `script:` expression; pass it through `env:` and quote the variable.
- Pin third-party actions to a full commit SHA with the version in a comment (`@<sha> # v4.2.0`); pin `actions/*` too when the project's policy (zizmor) asks for it.
- Start every workflow with `permissions: contents: read` and grant extra scopes per job; use OIDC (`id-token: write`) for cloud deploys instead of long-lived keys in secrets.
- Never check out or run pull request code in a `pull_request_target` or `workflow_run` job; those run with secrets and a write token. Use `pull_request` for builds and tests.
<!-- seniorkit:end id=security -->

<!-- seniorkit:begin id=testing hash=958b964fd5da -->
## Testing

- Write pytest tests for every behavior change, including invalid-input and unauthorized cases.
- Use pytest fixtures for setup and `tmp_path` for files; tests share no mutable state.
- Test views through Django's test client (`pytest-django` or `TestCase`), including permission checks.
- Test database code against a real database (the test database or testcontainers), not mocks.
<!-- seniorkit:end id=testing -->
