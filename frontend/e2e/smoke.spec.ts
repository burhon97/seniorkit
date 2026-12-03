import { expect, test, type Page } from '@playwright/test'

/** Fails the test on any CSP or Trusted Types violation, or uncaught error. */
function watchForViolations(page: Page) {
  const problems: string[] = []
  page.on('console', (m) => {
    if (m.type() === 'error' && /Content Security Policy|TrustedHTML|Trusted Type/i.test(m.text())) problems.push(m.text())
  })
  page.on('pageerror', (e) => problems.push(e.message))
  return problems
}

test('landing to docs, between docs, and deep links to a heading', async ({ page }) => {
  const problems = watchForViolations(page)

  await page.goto('./')
  await expect(page.getByRole('heading', { level: 1 })).toContainText('Senior-level, secure code')
  await page.getByRole('link', { name: 'Read the quick start' }).click()
  await expect(page.getByRole('heading', { level: 1, name: 'Quick start' })).toBeVisible()

  await page.getByRole('navigation', { name: 'Documentation' }).getByRole('link', { name: 'Audit checks' }).click()
  await expect(page.getByRole('table').first()).toBeVisible()

  // A deep link straight to a doc (GitHub Pages serves it through 404.html) and to a heading in it.
  await page.goto('./docs/ci#github-actions')
  await expect(page.getByRole('heading', { name: 'GitHub Actions' })).toBeInViewport()

  expect(problems).toEqual([])
})
