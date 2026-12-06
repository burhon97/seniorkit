import { describe, expect, it } from 'vitest'
import { docsMeta } from './src/entities/doc/model/meta.ts'
import { docHeads, landingHead, notFoundHead, renderHead, renderSitemap, siteUrl } from './seo.ts'

describe('seo', () => {
  it('gives the home page a canonical URL, preview tags, and structured data', () => {
    const head = renderHead(landingHead)
    expect(head).toContain(`<link rel="canonical" href="${siteUrl}" />`)
    expect(head).toContain('<meta property="og:image" content="https://')
    expect(head).toContain('<script type="application/ld+json">')
    const json = /<script type="application\/ld\+json">(.*)<\/script>/.exec(head)?.[1] ?? ''
    expect(JSON.parse(json)).toMatchObject({ '@type': 'SoftwareApplication', name: 'SeniorKit' })
  })

  it('gives each doc its own title, description, and canonical URL', () => {
    expect(docHeads.map((d) => d.slug)).toEqual(docsMeta.map((d) => d.slug))
    for (const doc of docHeads) {
      const head = renderHead(doc)
      expect(head).toContain(`<link rel="canonical" href="${siteUrl}docs/${doc.slug}" />`)
      expect(head).not.toContain('ld+json')
    }
  })

  it('keeps the 404 page out of the index', () => {
    const head = renderHead(notFoundHead)
    expect(head).toContain('<meta name="robots" content="noindex" />')
    expect(head).not.toContain('canonical')
  })

  it('escapes text in tags', () => {
    const head = renderHead({ title: 'a <b> & "c"', description: '"x" <y>', path: 'p' })
    expect(head).toContain('<title>a &lt;b&gt; &amp; "c"</title>')
    expect(head).toContain('content="&quot;x&quot; &lt;y&gt;"')
  })

  it('lists the home page and every doc in the sitemap', () => {
    const sitemap = renderSitemap()
    expect(sitemap).toContain(`<loc>${siteUrl}</loc>`)
    for (const d of docsMeta) expect(sitemap).toContain(`<loc>${siteUrl}docs/${d.slug}</loc>`)
  })
})
