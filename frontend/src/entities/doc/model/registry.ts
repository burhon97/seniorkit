// The docs the site shows, in sidebar order. Each is a Markdown file from the
// repository, bundled at build time as its own chunk, so the site and the
// GitHub docs never drift apart.

export type DocMeta = {
  slug: string
  title: string
  summary: string
  /** The file's path in the repository, e.g. docs/quick-start.md. */
  path: string
  load: () => Promise<string>
}

const raw = (m: { default: string }) => m.default

export const docs: readonly DocMeta[] = [
  {
    slug: 'quick-start',
    title: 'Quick start',
    summary: 'Install the CLI, add SeniorKit to Claude Code or Codex, and set up your first project.',
    path: 'docs/quick-start.md',
    load: () => import('@repo/docs/quick-start.md?raw').then(raw),
  },
  {
    slug: 'ai-commands',
    title: 'Claude Code and Codex commands',
    summary: 'Every /seniorkit: command you run from your AI assistant, and what it does.',
    path: 'plugin/README.md',
    load: () => import('@repo/plugin/README.md?raw').then(raw),
  },
  {
    slug: 'commands',
    title: 'CLI reference',
    summary: 'Every seniorkit command, flag, and exit code.',
    path: 'docs/commands.md',
    load: () => import('@repo/docs/commands.md?raw').then(raw),
  },
  {
    slug: 'agent-team',
    title: 'Agent team',
    summary: 'How SeniorKit picks the agents your project needs, and finds better ones on the web.',
    path: 'docs/agent-team.md',
    load: () => import('@repo/docs/agent-team.md?raw').then(raw),
  },
  {
    slug: 'checks',
    title: 'Audit checks',
    summary: 'What seniorkit audit looks for in each stack, and how to fix it.',
    path: 'docs/checks.md',
    load: () => import('@repo/docs/checks.md?raw').then(raw),
  },
  {
    slug: 'scoring',
    title: 'Scoring',
    summary: 'How the security, AI setup, and quality scores are computed.',
    path: 'docs/scoring.md',
    load: () => import('@repo/docs/scoring.md?raw').then(raw),
  },
  {
    slug: 'ci',
    title: 'CI',
    summary: 'SARIF for code scanning, job summaries, and baselines that gate only new findings.',
    path: 'docs/ci.md',
    load: () => import('@repo/docs/ci.md?raw').then(raw),
  },
  {
    slug: 'pack-authoring',
    title: 'Writing a pack',
    summary: 'Add support for a new stack without touching the core.',
    path: 'docs/pack-authoring.md',
    load: () => import('@repo/docs/pack-authoring.md?raw').then(raw),
  },
]

export function findDoc(slug: string): DocMeta | undefined {
  return docs.find((d) => d.slug === slug)
}

export function findDocByPath(path: string): DocMeta | undefined {
  return docs.find((d) => d.path === path)
}
