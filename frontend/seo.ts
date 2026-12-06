/**
 * Search and link-preview metadata for the site.
 *
 * The site is a single-page app on GitHub Pages, which has no SPA fallback but
 * 404.html. A doc served through 404.html answers with status 404, so search
 * engines drop it. The build therefore writes one HTML file per doc
 * (docs/<slug>.html, which Pages serves at /docs/<slug> with status 200), each
 * with its own title, description, canonical URL, and Open Graph tags, plus a
 * sitemap and a 404.html that asks not to be indexed.
 */
import { mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import { join, resolve } from 'node:path'
import type { Plugin } from 'vite'
import { docsMeta } from './src/entities/doc/model/meta.ts'

/** Where the site is published; links in the head and sitemap must be absolute. */
export const siteUrl = (process.env.SITE_URL ?? 'https://burhon97.github.io/seniorkit/').replace(/\/?$/, '/')

const siteName = 'SeniorKit'
const repoUrl = 'https://github.com/burhon97/seniorkit'

export type PageHead = {
  title: string
  description: string
  /** Path under the site root, without a leading slash; '' is the home page. */
  path: string
  /** Pages that must not be indexed (404) get no canonical URL or preview tags. */
  noindex?: boolean
}

export const landingHead: PageHead = {
  title: 'SeniorKit: senior-level, secure code from Claude Code and Codex',
  description:
    'Make Claude Code and OpenAI Codex write senior-level, secure code: rules for your stack, a senior agent team, hooks that block secrets, and a security audit. Free and open source.',
  path: '',
}

export const notFoundHead: PageHead = {
  title: 'Page not found · SeniorKit',
  description: landingHead.description,
  path: '404',
  noindex: true,
}

export const docHeads: (PageHead & { slug: string })[] = docsMeta.map((d) => ({
  slug: d.slug,
  title: `${d.title} · SeniorKit docs`,
  description: d.summary,
  path: `docs/${d.slug}`,
}))

const attr = (s: string) => s.replaceAll('&', '&amp;').replaceAll('"', '&quot;').replaceAll('<', '&lt;').replaceAll('>', '&gt;')
const text = (s: string) => s.replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;')

/** Structured data for the home page: what SeniorKit is, for rich results. */
function jsonLd(): string {
  const data = {
    '@context': 'https://schema.org',
    '@type': 'SoftwareApplication',
    name: siteName,
    description: landingHead.description,
    url: siteUrl,
    applicationCategory: 'DeveloperApplication',
    operatingSystem: 'macOS, Linux, Windows',
    offers: { '@type': 'Offer', price: '0', priceCurrency: 'USD' },
    license: 'https://www.apache.org/licenses/LICENSE-2.0',
    codeRepository: repoUrl,
    image: `${siteUrl}og.png`,
  }
  // "<" escaped so no string in the data can close the script element.
  return JSON.stringify(data).replaceAll('<', '\\u003c')
}

/** The head tags for one page, one per line, indented to match index.html. */
export function renderHead(page: PageHead): string {
  const url = siteUrl + page.path
  const tags = [`<title>${text(page.title)}</title>`, `<meta name="description" content="${attr(page.description)}" />`]
  if (page.noindex) {
    tags.push('<meta name="robots" content="noindex" />')
  } else {
    const image = `${siteUrl}og.png`
    tags.push(
      `<link rel="canonical" href="${attr(url)}" />`,
      `<meta property="og:type" content="${page.path === '' ? 'website' : 'article'}" />`,
      `<meta property="og:site_name" content="${siteName}" />`,
      `<meta property="og:title" content="${attr(page.title)}" />`,
      `<meta property="og:description" content="${attr(page.description)}" />`,
      `<meta property="og:url" content="${attr(url)}" />`,
      `<meta property="og:image" content="${attr(image)}" />`,
      '<meta property="og:image:width" content="1200" />',
      '<meta property="og:image:height" content="630" />',
      `<meta property="og:image:alt" content="${siteName}: senior-level, secure code from your AI assistant" />`,
      '<meta name="twitter:card" content="summary_large_image" />',
    )
    if (page.path === '') tags.push(`<script type="application/ld+json">${jsonLd()}</script>`)
  }
  return tags.join('\n    ')
}

export function renderSitemap(): string {
  const urls = [landingHead, ...docHeads].map((p) => `  <url><loc>${text(siteUrl + p.path)}</loc></url>`)
  return `<?xml version="1.0" encoding="UTF-8"?>\n<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">\n${urls.join('\n')}\n</urlset>\n`
}

const marker = '<!-- seo:head -->'

/** Fills index.html's head and, on build, writes the per-doc pages, 404.html, and sitemap.xml. */
export function seo(): Plugin {
  let outDir = 'dist'
  return {
    name: 'seniorkit-seo',
    configResolved(config) {
      outDir = resolve(config.root, config.build.outDir)
    },
    transformIndexHtml(html) {
      if (!html.includes(marker)) throw new Error(`index.html has no ${marker} marker`)
      return html.replace(marker, renderHead(landingHead))
    },
    closeBundle() {
      const index = readFileSync(join(outDir, 'index.html'), 'utf8')
      const landing = renderHead(landingHead)
      if (!index.includes(landing)) throw new Error('dist/index.html lost the head the seo plugin wrote')
      const withHead = (page: PageHead) => index.replace(landing, renderHead(page))
      mkdirSync(join(outDir, 'docs'), { recursive: true })
      for (const doc of docHeads) writeFileSync(join(outDir, 'docs', `${doc.slug}.html`), withHead(doc))
      writeFileSync(join(outDir, '404.html'), withHead(notFoundHead))
      writeFileSync(join(outDir, 'sitemap.xml'), renderSitemap())
    },
  }
}
