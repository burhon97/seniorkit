---
name: typescript-frontend-qa
description: QA-test this TypeScript frontend in a running browser session - start the app, walk every user flow, and check forms, states, navigation, accessibility, responsive layout, and console errors. Use when QA-testing a page, a feature, or the whole UI before a release.
---

# Frontend QA

Framework: next, react.

## Start the app

```sh
pnpm dev
```

Run it in the background and wait until the URL responds (`http://localhost:3000`). Stop it when you are done. If the port is already taken (`lsof -i :<port>`), start on a free one instead (`-- -p 3100`) and use that URL; never stop a process you did not start. If the app calls an API, start that too, or note which flows you could not test.

## Tools

- **Browser tools** (Claude in Chrome, the built-in browser, or another browser MCP) if your session has them: open the URL, click, type, read the page, and read console messages.
- **Playwright** is installed: run the existing end-to-end suite with `npx playwright test`, and for one-off checks a scratch script outside the repository.
- **Without a browser**, fetch pages with `curl -s -o /dev/null -w "%{http_code}"` and inspect the HTML (server-rendered content is in it); report the flows that need a browser as not tested.

## Checklist for every page and flow

1. **Renders:** no blank screen, no error overlay, no console errors or failed requests.
2. **Happy path:** the main task completes and the result is visible and correct.
3. **Forms:** required fields, too-long input, special characters and emoji, pasted text, leading or trailing spaces; error messages are specific, next to the field, and keep the user's input.
4. **States:** loading, empty, error (with a retry), and success; disabled buttons while a request is pending; a double click submits once.
5. **Navigation:** refresh on every page, open a deep link directly, browser back and forward, and a missing page (404).
6. **Keyboard and screen readers:** Tab reaches every control in a sensible order, focus is visible, Enter and Space work, Escape closes dialogs, images and icon buttons have names.
7. **Responsive:** a 375px-wide viewport has no horizontal scroll, overlapping text, or unreachable buttons.
8. **Resilience:** an offline or slow API shows an error state, not a crash; nothing sensitive appears in the URL, the page source, or the console.

## Evidence

For each bug, record the URL, the exact steps, what you saw (text, console message, status code), and a screenshot path when your tools can take one.
