import { createRequire } from 'node:module'
import { expect, test } from '@playwright/test'

// axe in a real browser, so color contrast is checked too (jsdom cannot).
// Injecting axe needs bypassCSP; the smoke test covers the CSP itself.
const axePath = createRequire(import.meta.url).resolve('axe-core/axe.min.js')

for (const colorScheme of ['light', 'dark'] as const) {
  test.describe(`${colorScheme} theme`, () => {
    test.use({ bypassCSP: true, colorScheme })
    for (const path of ['./', './docs/quick-start', './docs/checks', './nope']) {
      test(`${path} has no axe violations`, async ({ page }) => {
        await page.goto(path)
        await page.locator('main h1').first().waitFor()
        await page.addScriptTag({ path: axePath })
        const violations = await page.evaluate(async () => {
          const axe = (window as unknown as { axe: { run: () => Promise<{ violations: { id: string; nodes: { target: string[] }[] }[] }> } }).axe
          const r = await axe.run()
          return r.violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.target.join(' ')).join(', ')}`)
        })
        expect(violations).toEqual([])
      })
    }
  })
}
