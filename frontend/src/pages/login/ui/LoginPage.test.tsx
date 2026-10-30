import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import { expectNoA11yViolations } from '@/test/axe'
import { json, mockApi, problem } from '@/test/mockApi'
import { renderApp } from '@/test/renderApp'
import { returnPath } from '../model/returnPath'

const signedOut = { 'POST /v1/auth/refresh': () => problem(401) }

describe('LoginPage', () => {
  it('is accessible and links to GitHub sign-in on the API', async () => {
    mockApi(signedOut)
    renderApp('/login')
    expect(await screen.findByRole('link', { name: 'Continue with GitHub' })).toHaveAttribute('href', 'http://api.test/v1/auth/github/start')
    await expectNoA11yViolations()
  })

  it('validates input before calling the API', async () => {
    const user = userEvent.setup()
    const api = mockApi(signedOut)
    renderApp('/login')
    await user.click(await screen.findByRole('button', { name: 'Create an account' }))
    await user.type(screen.getByLabelText('Email'), 'not-an-email')
    await user.type(screen.getByLabelText('Password'), 'short')
    await user.click(screen.getByRole('button', { name: 'Create account' }))
    expect(screen.getByLabelText('Email')).toHaveAccessibleDescription('Enter a valid email address.')
    expect(screen.getByLabelText('Password')).toHaveAccessibleDescription('At least 12 characters. Use at least 12 characters.')
    expect(api.count('POST', '/v1/auth/register')).toBe(0)
  })

  it('shows the server message for a taken email', async () => {
    const user = userEvent.setup()
    mockApi({ ...signedOut, 'POST /v1/auth/register': () => problem(409, 'an account with this email already exists') })
    renderApp('/login')
    await user.click(await screen.findByRole('button', { name: 'Create an account' }))
    await user.type(screen.getByLabelText('Email'), 'dev@example.test')
    await user.type(screen.getByLabelText('Password'), 'a long password')
    await user.click(screen.getByRole('button', { name: 'Create account' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('an account with this email already exists')
  })

  it('a wrong password gets a generic message', async () => {
    const user = userEvent.setup()
    mockApi({ ...signedOut, 'POST /v1/auth/login': () => problem(401, 'invalid email or password') })
    renderApp('/login')
    await user.type(await screen.findByLabelText('Email'), 'dev@example.test')
    await user.type(screen.getByLabelText('Password'), 'wrong password')
    await user.click(screen.getByRole('button', { name: 'Sign in' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('invalid email or password')
  })

  it.each([
    ['account_exists', /sign in with your password/i],
    ['invalid_state', /expired/i],
    ['<script>alert(1)</script>', /^Sign-in failed\. Try again\.$/],
  ])('explains the GitHub error %s without echoing it', async (code, message) => {
    mockApi(signedOut)
    renderApp(`/login?error=${encodeURIComponent(code)}`)
    const alert = await screen.findByRole('alert')
    expect(alert).toHaveTextContent(message)
    expect(alert.textContent).not.toContain('<script>')
  })
})

describe('returnPath', () => {
  it.each([
    [{ from: '/reports/abc?severity=high' }, '/reports/abc?severity=high'],
    [{ from: '//evil.example' }, '/dashboard'],
    [{ from: '/\\evil.example' }, '/dashboard'],
    [{ from: '/\t/evil.example' }, '/dashboard'],
    [{ from: 'https://evil.example' }, '/dashboard'],
    [{ from: '/login' }, '/dashboard'],
    [null, '/dashboard'],
  ])('%j → %s', (state, want) => {
    expect(returnPath(state)).toBe(want)
  })
})

describe('signed in', () => {
  it('skips the form when already signed in', async () => {
    mockApi({ 'POST /v1/auth/refresh': () => json(200, { accessToken: 'a', tokenType: 'Bearer', expiresIn: 900, user: { id: '00000000-0000-4000-8000-000000000001', email: 'x@example.test', createdAt: '2026-01-01T00:00:00Z' } }), 'GET /v1/projects': () => json(200, { items: [] }) })
    const app = renderApp('/login')
    expect(await screen.findByRole('heading', { name: 'Projects' })).toBeInTheDocument()
    expect(app.location().pathname).toBe('/dashboard')
  })
})
