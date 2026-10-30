import axe from 'axe-core'
import { expect } from 'vitest'

/** Fails with a readable list of axe violations. jsdom has no layout, so contrast is checked in the browser instead. */
export async function expectNoA11yViolations(container: Element = document.body) {
  const results = await axe.run(container, {
    rules: { 'color-contrast': { enabled: false } },
  })
  expect(
    results.violations.map((v) => `${v.id}: ${v.help} → ${v.nodes.map((n) => n.target.join(' ')).join(', ')}`),
  ).toEqual([])
}
