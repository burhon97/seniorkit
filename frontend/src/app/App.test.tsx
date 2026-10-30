import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import { expectNoA11yViolations } from '@/test/axe'
import { project } from '@/test/fixtures'
import { json, mockApi, noContent, problem, session } from '@/test/mockApi'
import { renderApp } from '@/test/renderApp'
import { ErrorBoundary, RouteError } from './ErrorBoundary'

const signedOut = { 'POST /v1/auth/refresh': () => problem(401) }
const signedIn = { 'POST /v1/auth/refresh': () => json(200, session()) }

describe('routing and session', () => {
  it('shows the landing page to visitors, accessibly', async () => {
    mockApi(signedOut)
    renderApp('/')
    expect(screen.getByRole('heading', { level: 1, name: /senior-level, secure code/i })).toBeInTheDocument()
    expect(await screen.findByRole('link', { name: 'Sign in' })).toBeInTheDocument()
    await expectNoA11yViolations()
  })

  it('sends a signed-out visitor to login, then back to the page they wanted', async () => {
    const user = userEvent.setup()
    mockApi({
      ...signedOut,
      'POST /v1/auth/login': () => json(200, session()),
      'GET /v1/projects': () => json(200, { items: [project] }),
    })
    const app = renderApp('/dashboard')
    expect(await screen.findByRole('heading', { name: 'Sign in to SeniorKit' })).toBeInTheDocument()
    expect(app.location().pathname).toBe('/login')

    await user.type(screen.getByLabelText('Email'), 'dev@example.test')
    await user.type(screen.getByLabelText('Password'), 'a long password')
    await user.click(screen.getByRole('button', { name: 'Sign in' }))

    expect(await screen.findByRole('heading', { name: 'Projects' })).toBeInTheDocument()
    expect(app.location().pathname).toBe('/dashboard')
    expect(screen.getByText('dev@example.test')).toBeInTheDocument()
  })

  it('restores the session from the refresh cookie on load', async () => {
    const api = mockApi({ ...signedIn, 'GET /v1/projects': () => json(200, { items: [] }) })
    renderApp('/dashboard')
    expect(await screen.findByRole('heading', { name: 'No projects yet' })).toBeInTheDocument()
    expect(api.count('POST', '/v1/auth/refresh')).toBe(1)
    expect(api.calls.find((c) => c.url.endsWith('/v1/projects'))?.headers.get('Authorization')).toBe('Bearer access-1')
  })

  it('signs out: revokes the session, forgets cached data, and goes to login', async () => {
    const user = userEvent.setup()
    const api = mockApi({
      ...signedIn,
      'GET /v1/projects': () => json(200, { items: [project] }),
      'POST /v1/auth/logout': () => noContent(),
    })
    const app = renderApp('/dashboard')
    expect(await screen.findByRole('link', { name: 'go-api' })).toBeInTheDocument()
    expect(app.client.getQueryCache().getAll()).not.toHaveLength(0)

    await user.click(screen.getByRole('button', { name: 'Sign out' }))
    await waitFor(() => {
      expect(app.location().pathname).toBe('/login')
    })
    expect(api.count('POST', '/v1/auth/logout')).toBe(1)
    expect(app.client.getQueryCache().getAll()).toHaveLength(0)
    expect(screen.queryByText('dev@example.test')).not.toBeInTheDocument()
  })

  it('finishes GitHub sign-in on the callback page', async () => {
    mockApi({ ...signedIn, 'GET /v1/projects': () => json(200, { items: [] }) })
    const app = renderApp('/auth/callback')
    await waitFor(() => {
      expect(app.location().pathname).toBe('/dashboard')
    })
  })

  it('shows a not-found page for unknown paths', async () => {
    mockApi(signedOut)
    renderApp('/nope')
    expect(await screen.findByRole('heading', { name: 'Page not found' })).toBeInTheDocument()
  })
})

describe('error boundaries', () => {
  function Boom(): never {
    throw new Error('secret internal detail')
  }

  it('a route that throws shows a generic error inside the app', async () => {
    vi.spyOn(console, 'error').mockImplementation(() => {})
    mockApi(signedOut)
    renderApp('/', { routes: [{ path: '/', element: <Boom />, errorElement: <RouteError /> }] })
    expect(await screen.findByRole('heading', { name: 'Something went wrong' })).toBeInTheDocument()
    expect(screen.queryByText(/secret internal detail/)).not.toBeInTheDocument()
  })

  it('the top-level boundary catches errors outside the router', () => {
    vi.spyOn(console, 'error').mockImplementation(() => {})
    render(
      <ErrorBoundary>
        <Boom />
      </ErrorBoundary>,
    )
    expect(screen.getByRole('heading', { name: 'Something went wrong' })).toBeInTheDocument()
    expect(screen.queryByText(/secret internal detail/)).not.toBeInTheDocument()
  })
})
