import { screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { expectNoA11yViolations } from '@/test/axe'
import { mockApi, problem } from '@/test/mockApi'
import { renderApp } from '@/test/renderApp'

describe('quick start', () => {
  it('renders docs/quick-start.md with this deployment’s API URL and copyable commands', async () => {
    mockApi({ 'POST /v1/auth/refresh': () => problem(401) })
    renderApp('/quick-start')
    expect(await screen.findByRole('heading', { level: 1, name: 'Quick start' })).toBeInTheDocument()
    expect(screen.getByText(/seniorkit login --api-url http:\/\/api\.test/)).toBeInTheDocument()
    expect(screen.queryByText(/<API_URL>/)).not.toBeInTheDocument()
    expect(screen.getAllByRole('button', { name: 'Copy' }).length).toBeGreaterThanOrEqual(4)
    await expectNoA11yViolations()
  })
})
