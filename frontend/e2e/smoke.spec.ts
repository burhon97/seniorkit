import { expect, test, type Page } from '@playwright/test'

const apiUrl = process.env.E2E_API_URL ?? 'http://localhost:8080'

/** A minimal valid audit-report.v1 upload, as the CLI would send it. */
function upload(projectId: string) {
  return {
    projectId,
    projectName: 'e2e-project',
    report: {
      schemaVersion: 1,
      toolVersion: '0.1.0-e2e',
      generatedAt: new Date().toISOString(),
      packs: [{ id: 'go', version: '0.1.0' }],
      facets: { language: ['go'] },
      score: { overall: 61, categories: { security: 40, ai_setup: 90, quality: 75 } },
      summary: { critical: 1, high: 0, medium: 0, low: 0 },
      findings: [
        {
          checkId: 'go.sql-injection',
          category: 'security',
          severity: 'critical',
          confidence: 1,
          file: 'internal/db/users.go',
          line: 42,
          message: 'SQL built with fmt.Sprintf is passed to Query',
          fix: 'Use a parameterized query ($1) instead of string formatting.',
        },
      ],
      suppressed: [],
      checks: [{ id: 'go.sql-injection', category: 'security', severity: 'critical', title: 'SQL injection' }],
      errors: [],
    },
  }
}

/** Fails the test on any CSP or Trusted Types violation, or uncaught error. */
function watchForViolations(page: Page) {
  const problems: string[] = []
  page.on('console', (m) => {
    if (m.type() === 'error' && /Content Security Policy|TrustedHTML|Trusted Type/i.test(m.text())) problems.push(m.text())
  })
  page.on('pageerror', (e) => problems.push(e.message))
  return problems
}

test('sign up, create a key, upload a report, and read it on the dashboard', async ({ page, request }) => {
  const problems = watchForViolations(page)
  const email = `e2e-${String(Date.now())}@example.test`

  await page.goto('/')
  await expect(page.getByRole('heading', { level: 1 })).toContainText('Senior-level, secure code')
  await page.getByRole('link', { name: 'Sign in to the dashboard' }).click()

  await page.getByRole('button', { name: 'Create an account' }).click()
  await page.getByLabel('Email').fill(email)
  await page.getByLabel('Password').fill('e2e password that is long')
  await page.getByRole('button', { name: 'Create account' }).click()
  await expect(page.getByRole('heading', { name: 'No projects yet' })).toBeVisible()

  // The session survives a reload through the HttpOnly refresh cookie alone.
  await page.reload()
  await expect(page.getByRole('heading', { name: 'No projects yet' })).toBeVisible()
  expect(await page.evaluate(() => [window.localStorage.length, window.sessionStorage.length])).toEqual([0, 0])

  await page.getByRole('link', { name: 'API keys' }).first().click()
  await page.getByRole('button', { name: 'Create API key' }).click()
  await page.getByLabel('Name').fill('e2e')
  await page.getByRole('button', { name: 'Create key' }).click()
  const dialog = page.getByRole('dialog', { name: 'Copy your new API key' })
  const key = (await dialog.locator('code').textContent()) ?? ''
  expect(key).toMatch(/^sk_live_/)
  await dialog.getByRole('button', { name: 'Done' }).click()
  await expect(page.getByText(key)).toHaveCount(0)

  const res = await request.post(`${apiUrl}/v1/reports`, {
    headers: { Authorization: `Bearer ${key}` },
    data: upload(crypto.randomUUID()),
  })
  expect(res.status()).toBe(201)

  await page.getByRole('link', { name: 'Projects' }).click()
  await page.getByRole('link', { name: 'e2e-project' }).click()
  await expect(page.getByLabel('Overall score: 61 out of 100')).toBeVisible()
  await expect(page.getByText('SQL built with fmt.Sprintf is passed to Query')).toBeVisible()
  await page.getByLabel('Severity').selectOption('low')
  await expect(page).toHaveURL(/severity=low/)
  await expect(page.getByText('0 of 1 findings match')).toBeVisible()

  await page.getByRole('button', { name: 'Sign out' }).click()
  await expect(page).toHaveURL(/\/login$/)
  await page.goto('/dashboard')
  await expect(page).toHaveURL(/\/login$/)

  expect(problems).toEqual([])
})
