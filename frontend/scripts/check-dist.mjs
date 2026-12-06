// Checks the production build: the JavaScript and CSS that index.html loads up
// front stay under the gzip budget, index.html carries the CSP, and it has no
// inline script or style, which the CSP (security-headers.ts) would block.
// It also checks what seo.ts writes: a page per doc, the sitemap, and 404.html.
import { existsSync, readdirSync, readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { gzipSync } from 'node:zlib'

const budget = 200 * 1024
const dist = join(dirname(fileURLToPath(import.meta.url)), '..', 'dist')
const html = readFileSync(join(dist, 'index.html'), 'utf8')
const failures = []

// BASE_PATH (e.g. /seniorkit/ on GitHub Pages) prefixes every asset URL.
const base = process.env.BASE_PATH ?? '/'
const assets = [...html.matchAll(/<(?:script|link)\b[^>]*\b(?:src|href)="([^"]+\.(?:js|css))"/g)]
  .map((m) => m[1])
  .filter((url) => url.startsWith(base))
  .map((url) => url.slice(base.length))
let total = 0
for (const asset of assets) {
  const size = gzipSync(readFileSync(join(dist, asset))).length
  total += size
  console.log(`${(size / 1024).toFixed(1).padStart(7)} KB  ${asset}`)
}
console.log(`${(total / 1024).toFixed(1).padStart(7)} KB  initial load (gzip), budget ${String(budget / 1024)} KB`)
if (assets.length === 0) failures.push('found no scripts or stylesheets in dist/index.html')
if (total > budget) failures.push(`initial load is ${String(total)} bytes gzipped, over the ${String(budget)} budget`)

for (const m of html.matchAll(/<script\b([^>]*)>([\s\S]*?)<\/script>/g)) {
  // JSON-LD is data, not script: the browser never runs it, so the CSP does not apply.
  if (/\btype="application\/ld\+json"/.test(m[1])) continue
  if (!/\bsrc=/.test(m[1]) || m[2].trim() !== '') failures.push('index.html has an inline <script>; the CSP blocks it')
}
if (/<style\b/.test(html) || /\sstyle="/.test(html)) failures.push('index.html has inline styles; the CSP blocks them')
if (/\son[a-z]+="/i.test(html)) failures.push('index.html has an inline event handler; the CSP blocks it')
if (!/<meta http-equiv="Content-Security-Policy"/.test(html)) failures.push('index.html has no CSP meta tag (GitHub Pages cannot send the header)')

// Search: each doc has its own page (GitHub Pages would otherwise answer deep links with 404).
if (!/<link rel="canonical" href="https:\/\/[^"]+"/.test(html)) failures.push('index.html has no canonical URL')
const docPages = existsSync(join(dist, 'docs')) ? readdirSync(join(dist, 'docs')).filter((f) => f.endsWith('.html')) : []
if (docPages.length === 0) failures.push('dist/docs/ has no doc pages')
const sitemap = existsSync(join(dist, 'sitemap.xml')) ? readFileSync(join(dist, 'sitemap.xml'), 'utf8') : ''
for (const page of docPages) {
  const slug = page.slice(0, -'.html'.length)
  const doc = readFileSync(join(dist, 'docs', page), 'utf8')
  if (!doc.includes(`<link rel="canonical" href="`) || !doc.includes(`/docs/${slug}"`)) failures.push(`docs/${page} has no canonical URL of its own`)
  if (!sitemap.includes(`/docs/${slug}</loc>`)) failures.push(`sitemap.xml does not list docs/${slug}`)
}
const notFound = existsSync(join(dist, '404.html')) ? readFileSync(join(dist, '404.html'), 'utf8') : ''
if (!notFound.includes('<meta name="robots" content="noindex" />')) failures.push('404.html is missing or not marked noindex')
if (!existsSync(join(dist, 'og.png'))) failures.push('og.png, the link preview image, is missing')

if (failures.length > 0) {
  console.error(failures.map((f) => `FAIL: ${f}`).join('\n'))
  process.exit(1)
}
console.log(`dist OK: within budget, no inline script or style, ${String(docPages.length)} doc pages and a sitemap.`)
