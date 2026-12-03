// Checks the production build: the JavaScript and CSS that index.html loads up
// front stay under the gzip budget, index.html carries the CSP, and it has no
// inline script or style, which the CSP (security-headers.ts) would block.
import { readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { gzipSync } from 'node:zlib'

const budget = 200 * 1024
const dist = join(dirname(fileURLToPath(import.meta.url)), '..', 'dist')
const html = readFileSync(join(dist, 'index.html'), 'utf8')
const failures = []

// BASE_PATH (e.g. /senior-kit/ on GitHub Pages) prefixes every asset URL.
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
  if (!/\bsrc=/.test(m[1]) || m[2].trim() !== '') failures.push('index.html has an inline <script>; the CSP blocks it')
}
if (/<style\b/.test(html) || /\sstyle="/.test(html)) failures.push('index.html has inline styles; the CSP blocks them')
if (/\son[a-z]+="/i.test(html)) failures.push('index.html has an inline event handler; the CSP blocks it')
if (!/<meta http-equiv="Content-Security-Policy"/.test(html)) failures.push('index.html has no CSP meta tag (GitHub Pages cannot send the header)')

if (failures.length > 0) {
  console.error(failures.map((f) => `FAIL: ${f}`).join('\n'))
  process.exit(1)
}
console.log('dist OK: within budget, no inline script or style.')
