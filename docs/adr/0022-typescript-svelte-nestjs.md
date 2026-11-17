# ADR-0022: Svelte, SvelteKit, and NestJS in the TypeScript pack; 60 rules per pack

- Status: accepted
- Date: 2026-11-17

## Context

After ADR-0021 the TypeScript pack was full: 40 of 40 rules and 14 of 14 skills. Svelte and SvelteKit (frontend) and NestJS (backend) were the most common TypeScript frameworks still detected as nothing. A rule is at most 240 characters, so packing more frameworks into each rule with template branches stopped fitting.

## Decision

- **Raise the rule limit to 60, keep 14 skills.** Each project renders only the rules whose `when` matches, and the golden test still holds every generated file to its line budget, so more rules per pack do not lengthen any `CLAUDE.md`. Skills keep their limit: framework sections inside a skill fit well within its 80 rendered lines.
- **Frameworks.** `svelte` (from `svelte`), `sveltekit` (`@sveltejs/kit`), and `nestjs` (`@nestjs/core`). Svelte and SvelteKit get the frontend role; SvelteKit and NestJS the backend role. `validation: class-validator` keeps NestJS projects from being told to add Zod.
- **Typecheck, tested on the official starters** (`sv create`, `npm create vite -- --template svelte-ts`, `nest new`) by planting errors in `.svelte`, `+server.ts`, and `.ts` files:
  - Both Svelte starters typecheck through a `check` script running `svelte-check`, which also reads `.svelte` files; it counts like `typecheck` when svelte-check is installed (another project's `check` script may be something else).
  - Without that script, SvelteKit runs `svelte-kit sync` (`typegen: sveltekit`), then `svelte-check`; this passes even with `.svelte-kit/` deleted.
  - NestJS keeps `tsc --noEmit`.
  - The Next.js, Nuxt, and SvelteKit type generation steps share one verify entry, leaving one of the 8 slots free.
- **Rules (11 new).** The SvelteKit stack, server-only modules, `PUBLIC_*` variables, `+server.ts` handlers and form actions as public endpoints (checked inside, not only in a layout `load`), `{@html}`, security headers in `hooks.server.ts` and `kit.csp`; the NestJS stack, thin controllers, DTOs with a global `ValidationPipe`, and guards with a per-resource check. The helmet rule and check now cover NestJS.
- **Checks (4 new).** `typescript.svelte-html`, `typescript.sveltekit-public-secret`, `typescript.nest-no-validation-pipe`, and `typescript.nest-untyped-body` (`@Body() body: any`). `no-security-headers` accepts SvelteKit headers or `kit.csp`; `no-linter` accepts oxlint (the NestJS starter's linter). SvelteKit cookies are `httpOnly` and `secure` by default, so `insecure-cookie` does not read them.
- **Skills.** Svelte 5 sections (runes, snippets, `.svelte.ts` state, `load` and form actions, `<svelte:boundary>`, `$state.raw`) and NestJS and SvelteKit backend branches (controllers and DTOs, exception filters, `Test.createTestingModule`; `+server.ts`, `handleError`, `RequestEvent`).
- **Fixtures.** `sveltekit-app-clean`, `nestjs-api-clean`, `sveltekit-app-vuln`, and `nestjs-api-vuln`.

## Consequences

- **Vite alone is not a frontend next to a backend framework.** The `nest new` starter installs Vite for Vitest, and the API got frontend agents, seven frontend skills, and an empty "single-page app" stack line. Vite now makes a frontend only with React, Vue, or Svelte, or without Express, Fastify, or NestJS.
- `.svelte` files join the cross-stack checks and `.svelte-kit/` is skipped.
- The Vite QA hint (`-- --port 5174`) now also renders for React projects built with Vite.
- `nest-no-validation-pipe` reports the unchanged `nest new` starter (medium); it has no inputs yet, but adding the pipe is the first step NestJS's own docs give.
- The next frameworks (Remix, Astro, Hono, Solid) fit in the remaining 9 rule slots only if they need few rules each.
