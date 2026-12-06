// The docs the site shows, in sidebar order (meta.ts). Each is a Markdown file
// from the repository, bundled at build time as its own chunk, so the site and
// the GitHub docs never drift apart.
import { docsMeta, type DocPath } from './meta'

export type DocMeta = {
  slug: string
  title: string
  summary: string
  /** The file's path in the repository, e.g. docs/quick-start.md. */
  path: string
  load: () => Promise<string>
}

const raw = (m: { default: string }) => m.default

const loaders: Record<DocPath, () => Promise<string>> = {
  'docs/quick-start.md': () => import('@repo/docs/quick-start.md?raw').then(raw),
  'plugin/README.md': () => import('@repo/plugin/README.md?raw').then(raw),
  'docs/commands.md': () => import('@repo/docs/commands.md?raw').then(raw),
  'docs/agent-team.md': () => import('@repo/docs/agent-team.md?raw').then(raw),
  'docs/checks.md': () => import('@repo/docs/checks.md?raw').then(raw),
  'docs/scoring.md': () => import('@repo/docs/scoring.md?raw').then(raw),
  'docs/ci.md': () => import('@repo/docs/ci.md?raw').then(raw),
  'docs/pack-authoring.md': () => import('@repo/docs/pack-authoring.md?raw').then(raw),
}

export const docs: readonly DocMeta[] = docsMeta.map((d) => ({ ...d, load: loaders[d.path] }))

export function findDoc(slug: string): DocMeta | undefined {
  return docs.find((d) => d.slug === slug)
}

export function findDocByPath(path: string): DocMeta | undefined {
  return docs.find((d) => d.path === path)
}
