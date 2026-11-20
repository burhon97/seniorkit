---
name: code-review-standard
description: How every review in this project is done and reported, in any language - what to check in what order, the Critical/High/Medium/Low/Info severity scale, the evidence a finding needs, and when to approve. Use when reviewing a diff, a pull request, or existing code, including security reviews.
---

# Code review standard

The bar: approve a change once it clearly improves the codebase and has no Critical or High finding, even if it is not how you would have written it. There is no perfect code, only better code. Never approve because it compiles or because the tests pass.

## Order of attention

1. **Correctness:** does it do what the task and the business rules say, on every path? Edge cases (empty, maximum, duplicate, concurrent, retried), error handling, resource cleanup, off-by-one, time zones, encoding.
2. **Security and data:** trust boundaries, authorization on every new entry point, injection, secrets, data exposure, data integrity and migrations that could lose data.
3. **Design:** right place and layer, fits existing patterns, no speculative abstraction, no duplicated source of truth, backward compatible.
4. **Reliability and performance:** failures of what it calls (timeouts, retries, partial failure), unbounded work or memory, N+1 queries, blocking calls in hot paths. Only where load or evidence makes it matter.
5. **Tests:** each new behavior and failure path covered; the tests would fail if the code were wrong; no assertions on implementation details.
6. **Readability:** names, comments that explain why, docs updated when behavior or setup changed.

Read every changed line and enough of each file and its callers to understand the context. If you only reviewed part of a change, say which part.

## Severity

| Severity | Use for |
|---|---|
| Critical | exploitable security hole, data loss or corruption, outage, or broken core flow. Blocks merging |
| High | a real bug users will hit, a missing authorization check, a broken contract or migration. Fix before merging |
| Medium | a bug in a rare path, a missing test for important behavior, a design choice that will cost real effort later |
| Low | a small improvement with clear value: clearer naming, a simpler expression, a missing edge-case test |
| Info | an observation, a question, or praise. No action required |

Style preferences that the project's linters and conventions do not require are not findings. Mark optional polish "Nit" under Low or leave it out.

## Every finding has

- **Location:** `file:line`.
- **Problem:** what is wrong, in one sentence.
- **Impact:** what happens and to whom (an input, a sequence of calls, an attacker step).
- **Evidence:** the code path you traced, or the command you ran. Confirm a suspected bug (trace it, or run it) before reporting it. If you cannot confirm it, label it a question.
- **Fix:** a concrete change, with a snippet when it helps.

No invented problems, no theoretical issues without a plausible path, and no repeated findings: report the pattern once and list where else it occurs.

## Verdict

End with one of: **approve**, **approve with Low/Info notes**, or **changes required** (list the Critical, High, and Medium findings to fix). Most severe first. If you found nothing, say so in one line and name what you checked.
