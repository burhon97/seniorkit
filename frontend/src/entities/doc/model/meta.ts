// The docs the site shows, in sidebar order: data only, with no imports, so the
// build (vite.config.ts) can read it to write each doc's page head and the sitemap.

export const docsMeta = [
  {
    slug: 'quick-start',
    title: 'Quick start',
    summary: 'Install the CLI, add SeniorKit to Claude Code or Codex, and set up your first project.',
    path: 'docs/quick-start.md',
  },
  {
    slug: 'ai-commands',
    title: 'Claude Code and Codex commands',
    summary: 'Every /seniorkit: command you run from your AI assistant, and what it does.',
    path: 'plugin/README.md',
  },
  {
    slug: 'commands',
    title: 'CLI reference',
    summary: 'Every seniorkit command, flag, and exit code.',
    path: 'docs/commands.md',
  },
  {
    slug: 'agent-team',
    title: 'Agent team',
    summary: 'How SeniorKit picks the agents your project needs, and finds better ones on the web.',
    path: 'docs/agent-team.md',
  },
  {
    slug: 'checks',
    title: 'Audit checks',
    summary: 'What seniorkit audit looks for in each stack, and how to fix it.',
    path: 'docs/checks.md',
  },
  {
    slug: 'scoring',
    title: 'Scoring',
    summary: 'How the security, AI setup, and quality scores are computed.',
    path: 'docs/scoring.md',
  },
  {
    slug: 'ci',
    title: 'CI',
    summary: 'SARIF for code scanning, job summaries, and baselines that gate only new findings.',
    path: 'docs/ci.md',
  },
  {
    slug: 'pack-authoring',
    title: 'Writing a pack',
    summary: 'Add support for a new stack without touching the core.',
    path: 'docs/pack-authoring.md',
  },
] as const

export type DocPath = (typeof docsMeta)[number]['path']
