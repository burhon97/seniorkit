---
name: generic-phoenix-qa
description: QA-test this Phoenix app as a running server - start it, then exercise its pages, LiveViews, and JSON endpoints for success, validation, auth, CSRF, errors, and concurrency. Use when QA-testing a feature, a route, or the whole app before a release.
---

# Phoenix QA

## Start the app

Use a local or test database only (never a shared or production one), then start the server in the background:

```sh
mix setup        # or: mix deps.get && mix ecto.setup
mix phx.server
```

The generated `config/dev.exs` listens on port 4000, or on `PORT` when it reads that variable. If the port is taken (`lsof -i :4000`), set a free one; never stop a process you did not start. Wait until it answers (`curl -s -o /dev/null -w "%{http_code}" "$BASE/"`), set `BASE` to its URL, and stop the server when you finish. `mix phx.routes` lists every route to test.

## Request matrix

| Case | Expect |
| --- | --- |
| Valid request or form submit | 2xx, a redirect, or the LiveView updated, with exactly the documented data |
| Invalid, missing, or too-long fields | Changeset errors shown (or 422 JSON); nothing saved |
| Unknown or extra params | Ignored by the changeset `cast`, never written |
| Malformed JSON, empty body | 400, not 500 |
| Signed out, expired session | Redirect to sign-in or 401, for controllers and LiveView `mount` alike |
| Another user's record by id | 403 or 404, never the data |
| Browser `POST` without the CSRF token | Rejected (`Plug.CSRFProtection.InvalidCSRFTokenError`, 403) |
| Double submit, 20 parallel writes | No duplicates (unique constraints hold), no 500s |

## LiveView

- Reload and use back navigation mid-flow: state is restored or the user is told; no crash loop.
- Kill the connection (offline in the browser, then online): the page reconnects and no input is lost silently.
- Send an event with a forged id or payload (from the browser console): the server checks authorization in `handle_event`, not only in `mount`.

## Also check

- Production-mode errors show a generic page, never a stack trace or Ecto query; logs filter passwords and tokens.
- Mail (Swoosh mailbox preview at `/dev/mailbox` when configured) and background jobs go nowhere real.
- Run the existing suite with `mix test` and report failures.

## Evidence

For each bug, record the exact request or click path, the status, the response, and the matching server log lines.
