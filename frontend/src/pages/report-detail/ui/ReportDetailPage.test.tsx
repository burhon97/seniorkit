import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import { expectNoA11yViolations } from '@/test/axe'
import { finding, report, reportId } from '@/test/fixtures'
import { json, mockApi, problem, session } from '@/test/mockApi'
import { renderApp } from '@/test/renderApp'

const signedIn = { 'POST /v1/auth/refresh': () => json(200, session()) }

function serve(findings: Record<string, unknown>[]) {
  return mockApi({ ...signedIn, [`GET /v1/reports/${reportId}`]: () => json(200, report(findings)) })
}


describe('report detail', () => {
  it('shows scores per category and findings, most severe first', async () => {
    serve([finding(3), finding(0), finding(1)])
    renderApp(`/reports/${reportId}`)
    expect(await screen.findByLabelText('Overall score: 44 out of 100')).toBeInTheDocument()
    expect(screen.getByLabelText('Security score: 20 out of 100')).toBeInTheDocument()
    expect(screen.getByLabelText('AI setup score: 70 out of 100')).toBeInTheDocument()
    const list = screen.getAllByRole('listitem').filter((li) => li.classList.contains('sk-issue'))
    expect(list.map((li) => within(li).getByText(/Critical|High|Medium|Low/).textContent)).toEqual(['Critical', 'High', 'Low'])
    expect(screen.getByText('internal/db/q0.go:1')).toBeInTheDocument()
    await expectNoA11yViolations()
  })

  it('pages through 2000 findings 50 at a time, with the page in the URL', async () => {
    const user = userEvent.setup()
    serve(Array.from({ length: 2000 }, (_, i) => finding(i)))
    const app = renderApp(`/reports/${reportId}`)
    expect(await screen.findByText('2000 findings')).toBeInTheDocument()
    expect(document.querySelectorAll('.sk-issue')).toHaveLength(50)
    expect(screen.getByText('Page 1 of 40')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Next' }))
    expect(screen.getByText('Page 2 of 40')).toBeInTheDocument()
    expect(app.location().search).toBe('?page=2')
  })

  it('keeps filters in the URL and restores them from it', async () => {
    const user = userEvent.setup()
    serve(Array.from({ length: 8 }, (_, i) => finding(i)))
    const app = renderApp(`/reports/${reportId}?severity=critical`)
    expect(await screen.findByText('2 of 8 findings match')).toBeInTheDocument()
    expect(screen.getByLabelText('Severity')).toHaveValue('critical')

    await user.selectOptions(screen.getByLabelText('Category'), 'quality')
    expect(new URLSearchParams(app.location().search).get('category')).toBe('quality')
    expect(screen.getByText('1 of 8 findings match')).toBeInTheDocument()

    await user.type(screen.getByLabelText('Search'), 'q0.go')
    expect(new URLSearchParams(app.location().search).get('q')).toBe('q0.go')

    await user.click(screen.getByRole('button', { name: 'Clear filters' }))
    expect(app.location().search).toBe('')
    expect(screen.getByText('8 findings')).toBeInTheDocument()
  })

  it('renders HTML in report text as text', async () => {
    serve([finding(0, { message: '<img src=x onerror="alert(1)">', fix: '<script>alert(2)</script>' })])
    const { container } = renderApp(`/reports/${reportId}`)
    expect(await screen.findByText('<img src=x onerror="alert(1)">')).toBeInTheDocument()
    expect(screen.getByText('<script>alert(2)</script>')).toBeInTheDocument()
    expect(container.querySelector('img, script')).toBeNull()
  })

  it('copies a fix prompt for a finding', async () => {
    const user = userEvent.setup()
    const writeText = vi.spyOn(navigator.clipboard, 'writeText').mockResolvedValue()
    serve([finding(0)])
    renderApp(`/reports/${reportId}`)
    await user.click(await screen.findByRole('button', { name: 'Copy fix prompt' }))
    expect(writeText).toHaveBeenCalledOnce()
    expect(writeText.mock.calls[0]?.[0]).toContain('go.sql-injection (critical, quality) at internal/db/q0.go:1')
  })

  it.each([
    ['another account’s report', `/reports/${reportId}`],
    ['a malformed id', '/reports/not-a-uuid'],
  ])('shows not found for %s', async (_, url) => {
    const api = mockApi({ ...signedIn, [`GET /v1/reports/${reportId}`]: () => problem(404) })
    renderApp(url)
    expect(await screen.findByRole('alert')).toHaveTextContent('Report not found')
    if (url.includes('not-a-uuid')) expect(api.calls.some((c) => c.url.includes('/v1/reports/'))).toBe(false)
  })
})

