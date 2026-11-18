# ADR-0030: Web add-on pack (HTML, CSS, SCSS, Sass)

- Status: accepted
- Date: 2026-11-18

## Context

HTML and stylesheets live in three kinds of projects: TypeScript frontends (React, Vue, Angular), server-rendered apps (Django, Laravel, Spring with Thymeleaf, Go templates), and static sites with no build at all. The TypeScript pack already gives frontends accessibility and security guidance; server templates and static sites had none, and no pack ran a CSS or HTML linter.

## Decision

- **An add-on pack** (ADR 0027) applying on `**/*.html`, `*.css`, `*.scss`, or `*.sass`. Facets: `markup: html`, `styles` (css, scss, sass), `lint` (stylelint, html-validate, htmlhint, from their config files), `css_framework` (tailwind, bootstrap).
- **No duplicate guidance for TypeScript frontends.** The `web-html` and `web-css` skills and the semantic-HTML and accessibility-testing rules apply when the project has no TypeScript; they have no role, so a Django or Spring backend developer who edits templates gets them. Sass, Tailwind, and third-party-script rules apply everywhere.
- **Verify.** `npx --no-install stylelint --allow-empty-input`, `html-validate`, or `htmlhint` on the project's files, only with the project's config. `npx --no-install` fails when the dependencies are not installed, so the hook now checks `node_modules/.bin/<tool>` (in the step's folder or a parent, for hoisted workspaces) and skips the step with a warning when the tool is missing; the Solidity pack's solhint and Hardhat steps benefit too.
- **Checks (10).** Tag checks need "a tag without attribute X", which RE2 cannot say with lookahead; the patterns list the tag's attributes and allow every name except the excluded ones, built from a trie of the excluded names (`alt`, `aria-label`, `aria-labelledby`, `role` for images; `lang` and Thymeleaf's `th:replace`/`layout:decorate` for pages). A bound attribute (`[alt]`, `:alt`) ends the match, so Angular and Vue templates are not reported. Tuned on real projects:
  - SRI is required only for versioned public CDNs (jsDelivr, unpkg, cdnjs, jQuery, Bootstrap CDN, Google Hosted Libraries); analytics and font services cannot use it.
  - A removed outline is reported only in a `:focus` rule, not in `[tabindex="-1"]:focus` or modal resets (Bootstrap, Tabler, normalize.css), and not in a file that styles `:focus-visible`.
  - Sass `@import` is reported once per file (Primer CSS had 155 lines), through the `at` group (ADR 0029).
  - `lang` is not required in fragments, partials, and includes, or in Thymeleaf pages that take their `<html>` from a layout (Spring PetClinic).
  - Generated reports and docs (`htmlcov/`, `_build/`, `_site/`, `site/`, Javadoc, Storybook and Playwright output) are skipped.
- **Release gate.** SC30 selects fixtures with SCSS and requires at least 8 Web issue types.

## Consequences

- The hook was tested end to end in Docker on a static site: a clean commit passes, an unknown CSS property (stylelint) and broken nesting (html-validate) each block it, and with `node_modules` removed both steps are skipped with a warning.
- The remaining findings on the real projects were real: jQuery and fonts over http in MDN examples, images without alt text in djangoproject.com, and a missing `lang` in the Angular RealWorld app.
- Code examples inside templates (an `<html>` in a highlighted snippet) can be reported; they are rare and low.
