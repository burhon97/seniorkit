import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import { docs } from '@/entities/doc'
import { expectNoA11yViolations } from '@/test/axe'
import { renderApp } from '@/test/renderApp'
import { ErrorBoundary } from './ErrorBoundary'

describe('site', () => {
  it('shows the landing page with no sign-in, accessibly', async () => {
    renderApp('/')
    expect(screen.getByRole('heading', { level: 1, name: /senior-level, secure code/i })).toBeInTheDocument()
    expect(screen.queryByText(/sign in|sign up|log in/i)).not.toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Read the quick start' })).toHaveAttribute('href', '/docs/quick-start')
    await expectNoA11yViolations()
  })

  it('renders a doc from the repository, with the docs navigation', async () => {
    renderApp('/docs/quick-start')
    expect(await screen.findByRole('heading', { level: 1, name: 'Quick start' })).toBeInTheDocument()
    const nav = screen.getByRole('navigation', { name: 'Documentation' })
    expect(nav.querySelectorAll('a')).toHaveLength(docs.length)
    expect(within(nav).getByRole('link', { name: 'Quick start', current: 'page' })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Edit this page on GitHub' })).toHaveAttribute(
      'href',
      'https://github.com/burhon97/senior-kit/blob/main/docs/quick-start.md',
    )
    await expectNoA11yViolations()
  })

  it('moves between docs inside the site', async () => {
    const user = userEvent.setup()
    const app = renderApp('/docs/quick-start')
    await screen.findByRole('heading', { level: 1, name: 'Quick start' })
    await user.click(within(screen.getByRole('navigation', { name: 'Documentation' })).getByRole('link', { name: 'CLI reference' }))
    expect(await screen.findByRole('heading', { level: 1, name: 'Command reference' })).toBeInTheDocument()
    expect(app.location().pathname).toBe('/docs/commands')
  })

  it('renders every doc in the registry with tables and no raw HTML', async () => {
    for (const doc of docs) {
      const view = renderApp(`/docs/${doc.slug}`)
      expect(await screen.findByRole('heading', { level: 1 })).toBeInTheDocument()
      expect(view.container.textContent).not.toContain('<!--')
      view.unmount()
    }
  })

  it('shows not found for an unknown doc or page', async () => {
    renderApp('/docs/nope')
    expect(await screen.findByRole('heading', { name: 'Page not found' })).toBeInTheDocument()
    const other = renderApp('/nope')
    expect(await other.findAllByRole('heading', { name: 'Page not found' })).not.toHaveLength(0)
  })
})

describe('ErrorBoundary', () => {
  it('shows a fallback without error details', () => {
    vi.spyOn(console, 'error').mockImplementation(() => {})
    function Boom(): never {
      throw new Error('secret detail')
    }
    render(
      <ErrorBoundary>
        <Boom />
      </ErrorBoundary>,
    )
    expect(screen.getByRole('alert')).toHaveTextContent('Something went wrong')
    expect(screen.queryByText(/secret detail/)).not.toBeInTheDocument()
  })
})
