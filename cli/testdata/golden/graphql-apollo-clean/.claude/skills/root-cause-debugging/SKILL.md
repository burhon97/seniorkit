---
name: root-cause-debugging
description: Find and fix the root cause of a bug, failing test, crash, flaky behavior, build failure, or performance problem in any language, instead of patching the symptom. Use before proposing any fix for unexpected behavior.
---

# Root-cause debugging

Rule: no fix before you can explain the cause. A symptom fix moves the bug somewhere harder to find. Methodical debugging is faster than guess-and-check, especially under time pressure.

## 1. Observe

- Read the whole error message and stack trace. The first frame in project code is usually more telling than the last.
- Reproduce it reliably: exact command, input, environment, and versions. If you cannot reproduce it, gather more data (logs, inputs, timing) instead of guessing.
- Check what changed: `git diff`, `git log` since it last worked, dependency or lock-file updates, config, environment, data.

## 2. Locate

- Find a working example of the same thing in the codebase or the library's docs, and list every difference from the broken one, however small.
- In a multi-part system (client, API, queue, database), check the data at each boundary once to find where it first goes wrong; then focus on that component.
- Trace the bad value backwards to where it was first produced. Fix it there, not where it surfaced.
- For a regression with a known good commit, bisect (`git bisect`) instead of reading history.

## 3. Hypothesize and test

- State one hypothesis: "X causes it because Y." Test it with the smallest change or probe, one variable at a time.
- If it is wrong, discard it and form a new one. Do not stack a second fix on a failed first one; revert it.
- Say plainly what you do not understand yet.

## 4. Fix

1. Write a test that reproduces the bug and fails for the right reason.
2. Make one change that removes the cause. No "while I'm here" refactoring.
3. Run the new test, the surrounding suite, and the project's checks.
4. Confirm the original symptom is gone in the way it was reported (the command, the page, the request), not only in the test.
5. Remove temporary logging and probes.

## Stop signs

- **Three failed fixes** for the same bug: stop. Each fix revealing a new problem elsewhere points to a design issue. Report what you learned and discuss the design before trying again.
- **"Just try X and see"**, "quick fix now, investigate later", "skip the test, I'll check by hand": you are guessing. Go back to step 2.
- **Flaky or timing-dependent:** look for shared state, ordering assumptions, missing awaits or joins, real clocks, and network calls in tests. Wait for the condition, never for a fixed sleep.
- **No root cause after a real investigation:** say so, record what you ruled out, and add the logging or error handling that will catch it next time. Do not present a workaround as a fix.

## Report

The cause in one or two sentences, the evidence that proves it, the fix, the test that guards it, and the commands you ran with their results.
