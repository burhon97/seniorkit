# ADR-0021: Vue, Nuxt, and Angular in the TypeScript pack

- Status: accepted
- Date: 2026-11-17

## Context

The TypeScript pack detected React, Next.js, Vite, Express, and Fastify. Vue, Nuxt, and Angular projects matched the pack (they have a `package.json`) but no framework facet, so they got no frontend or backend skills: only the generic TypeScript rules. These frameworks share everything else with the pack (package managers, lint, typecheck, Vitest/Jest/Playwright, `npm audit`), so a separate pack per framework would duplicate it and split one project's config across packs.

## Decision

- **Frameworks, not packs.** `framework` gains `vue`, `nuxt`, and `angular` (from `vue`, `nuxt`, `@angular/core` in `package.json`). The frontend role applies to all three; the backend role also to Nuxt, whose `server/` routes are a Nitro API.
- **Same skill ids, framework sections.** The pack was at the schema's 14-skill limit, and a project only ever needs one framework's version of a skill. The React-specific skills (architecture, data, performance) branch on the framework in their template, including the frontmatter description; the shared ones (accessibility, security, testing, QA, and the backend skills) gain short Vue, Nuxt, or Angular branches. React and Next.js output is unchanged byte for byte (the golden files did not move).
- **Typecheck, tested on the official starters** (create-vue, `nuxi init`, `ng new`) by planting a type error and checking that the pre-commit hook blocks it:
  - `typegen: nuxt` (Nuxt 3+) runs `nuxi prepare` first, because `tsconfig.json` extends the generated `.nuxt/` configs.
  - `typechecker` records the installed compilers (`tsc`, `vue-tsc`). `vue-tsc` replaces `tsc`, which skips `.vue` files. The Nuxt starter has no `typescript` package, so `npx --no-install tsc` failed every commit; Nuxt now typechecks only with a compiler installed.
  - `tsconfig: solution` (a root `tsconfig.json` with `"files": []` and references, as in Nuxt 4 and Angular) adds `-b`: plain `tsc --noEmit` and `vue-tsc --noEmit` checked nothing there and let the planted error through.
  - Angular runs `ngc -p tsconfig.app.json --noEmit`, the only one of these that also type-checks templates.
  - A `type-check` script (the create-vue name) counts like `typecheck`.
- **Rules within budget.** The pack was at 39 of 40 rules, so existing rules (server-only code, public env variables, public endpoints, unsafe HTML, security headers) became templates with a Nuxt or Angular branch, and the Zod/Valibot and Vitest/Jest pairs became one rule each with identical output. That made room for the stack rule and separate `tsc`, `vue-tsc`, and `ngc` typecheck commands.
- **Facet-only changes are saved.** `typechecker` is new on every TypeScript project but changes no generated file there, so `update` said "Up to date", saved nothing, and the audit reported `ai.stale-config` forever. `init` and `update` now record the detected stack when only it changed (with `--yes` or in a terminal, never with `--dry-run`).
- **Checks.** `typescript.vue-html` (`v-html` without DOMPurify), `typescript.angular-bypass-sanitizer` (`bypassSecurityTrust*`), and `typescript.nuxt-public-secret` (`NUXT_PUBLIC_*SECRET` or a secret-named key in `runtimeConfig.public`). `unvalidated-body` and `insecure-cookie` read h3's `readBody`/`getQuery`/`setCookie(event`, and `no-security-headers` accepts `routeRules` headers or `nuxt-security`.
- **Fixtures.** `nuxt-app-clean`, `angular-app-clean`, `nuxt-app-vuln`, and `angular-app-vuln`.

## Consequences

- `ngc` reads `tsconfig.app.json`, the Angular CLI's name; a workspace that renamed it, or a library project, needs its own `typecheck` script.
- create-vue's `lint` script runs `--fix`, so the pre-commit hook can rewrite files; that is the project's script, as in any other stack.
- A Vue project without `vue-tsc` or a `type-check` script typechecks only `.ts` files.
- Raising the 14-skill or 40-rule limit is still open if a fourth frontend framework (Svelte, SvelteKit) needs more than branches.
