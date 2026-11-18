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

<!-- seniorkit:begin id=stack hash=e776f7b7f5cc -->
## Stack

- Static site: HTML and SCSS.
<!-- seniorkit:end id=stack -->

<!-- seniorkit:begin id=commands hash=8e9bcbd43ca6 -->
## Commands

- Lint styles: `npx stylelint "**/*.{css,scss}"` pages: `npx html-validate "**/*.html"`.
<!-- seniorkit:end id=commands -->

<!-- seniorkit:begin id=architecture hash=4348df1bd8d0 -->
## Architecture

- Write semantic HTML: landmarks (`header`, `nav`, `main`, `footer`), one `h1` and ordered headings, `button` for actions and `a href` for navigation, `label` for every input, and `alt` on every image.
- Keep styles maintainable: design tokens as custom properties (`--color-primary`), `rem` for type and spacing, mobile-first media queries, low-specificity class selectors, and no `!important` outside utilities.
- Load Sass partials with `@use` and `@forward`, never `@import` (removed in Dart Sass 3); keep variables, mixins, and functions in modules and nest selectors at most three levels.
<!-- seniorkit:end id=architecture -->

<!-- seniorkit:begin id=security hash=a832bc342bd7 -->
## Security

- Never load scripts from a CDN without `integrity` and `crossorigin`, over `http://`, or with inline handlers (`onclick=`) and inline scripts that force `unsafe-inline` into the Content Security Policy.
<!-- seniorkit:end id=security -->

<!-- seniorkit:begin id=testing hash=02e5ca01cb2e -->
## Testing

- Check changed pages with the keyboard alone (Tab, Enter, Escape, visible focus) and an automated scan (axe, Lighthouse); fix contrast below 4.5:1 and missing names before merging.
<!-- seniorkit:end id=testing -->
