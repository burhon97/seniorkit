---
name: generic-rails-qa
description: QA-test this Rails app as a running server - start it, then exercise its pages and endpoints for success, validation, auth, CSRF, errors, and concurrency. Use when QA-testing a feature, a controller, or the whole app before a release.
---

# Rails QA

## Start the app

Prepare a local or test database only (never a shared or production one), then start the server in the background:

```sh
bin/rails db:prepare
bin/rails server -p 3000
```

If port 3000 is taken (`lsof -i :3000`), use a free one with `-p`; never stop a process you did not start. Wait until it answers (`curl -s -o /dev/null -w "%{http_code}" "$BASE/up"` on Rails 7.1+, otherwise `/`), set `BASE` to its URL, and stop the server when you finish. Read `config/routes.rb` (or `bin/rails routes`) for every route to test.

## Request matrix

Call each route with `curl -s -i` (JSON) or in the browser (HTML) and check the status, the body, and the database afterwards:

| Case | Expect |
| --- | --- |
| Valid request | 2xx or a redirect, with exactly the documented fields |
| Invalid, missing, too-long, or extra params | 422 with field errors (or the form re-rendered); nothing saved; extra params ignored, never assigned |
| Malformed JSON, empty body | 400, not 500 |
| Signed out, expired session, tampered cookie | Redirect to sign-in or 401 |
| Another user's record by id | 403 or 404, never the data |
| HTML form `POST` without the CSRF token | Rejected (422 `InvalidAuthenticityToken`) |
| Unknown id or route, wrong method | 404 |
| Double submit, 20 parallel writes | No duplicates (unique indexes hold), no 500s |
| Upload of the wrong type or size | Rejected with a clear message |

## Also check

- Error pages in production mode never show backtraces, SQL, or params; filtered params (`password`, tokens) are `[FILTERED]` in `log/`.
- Mail and background jobs the feature triggers: open the mail preview or the job log, and confirm nothing is sent to real addresses.
- N+1 queries: watch `log/development.log` while loading list pages.
- Run the existing suite (`bin/rails test`, or `bundle exec rspec` when the project uses RSpec) and report failures.

## Evidence

For each bug, record the exact request (`curl` command or click path), the status, the response, and the matching log lines.
