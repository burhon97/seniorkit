import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import { expectNoA11yViolations } from '@/test/axe'
import { project, reportId } from '@/test/fixtures'
import { json, mockApi, problem, session } from '@/test/mockApi'
import { renderApp } from '@/test/renderApp'

const signedIn = { 'POST /v1/auth/refresh': () => json(200, session()) }

describe('dashboard project list', () => {
  it('shows a loading state, then each project with score, trend, and a link to its latest report', async () => {
    let release = () => {}
    const gate = new Promise<void>((r) => (release = r))
    mockApi({
      ...signedIn,
      'GET /v1/projects': async () => {
        await gate
        return json(200, { items: [project, { ...project, id: '33333333-3333-4333-8333-333333333333', name: 'fresh', reportCount: 0, latestScore: undefined, latestReportId: undefined, latestReportAt: undefined, recentScores: [] }] })
      },
    })
    renderApp('/dashboard')
    expect(await screen.findByText('Loading projects…')).toBeInTheDocument()
    release()

    expect(await screen.findByRole('link', { name: 'go-api' })).toHaveAttribute('href', `/reports/${reportId}`)
    expect(screen.getByLabelText('go-api score: 44 out of 100')).toBeInTheDocument()
    expect(screen.getByRole('img', { name: 'Last 3 scores: 30, 38, 44' })).toBeInTheDocument()
    expect(screen.getByText('fresh')).not.toHaveAttribute('href')
    expect(screen.getByText('No score yet')).toBeInTheDocument()
    await expectNoA11yViolations()
  })

  it('shows CLI instructions when there are no projects', async () => {
    mockApi({ ...signedIn, 'GET /v1/projects': () => json(200, { items: [] }) })
    renderApp('/dashboard')
    expect(await screen.findByRole('heading', { name: 'No projects yet' })).toBeInTheDocument()
    expect(within(screen.getByRole('region', { name: 'No projects yet' })).getByText('seniorkit audit --upload')).toBeInTheDocument()
    await expectNoA11yViolations()
  })

  it('shows an error with a retry', async () => {
    const user = userEvent.setup()
    let fail = true
    mockApi({ ...signedIn, 'GET /v1/projects': () => (fail ? problem(500) : json(200, { items: [project] })) })
    renderApp('/dashboard')
    expect(await screen.findByRole('alert')).toHaveTextContent('Something went wrong on our side')
    fail = false
    await user.click(screen.getByRole('button', { name: 'Try again' }))
    expect(await screen.findByRole('link', { name: 'go-api' })).toBeInTheDocument()
  })

  it('treats a malformed response as an error, not as data', async () => {
    mockApi({ ...signedIn, 'GET /v1/projects': () => json(200, { items: [{ id: 'nope' }] }) })
    renderApp('/dashboard')
    expect(await screen.findByRole('alert')).toHaveTextContent('Could not load your projects')
  })
  it('picks up uploads made from the CLI when the dashboard is shown again', async () => {
    const user = userEvent.setup()
    let items: (typeof project)[] = []
    mockApi({ ...signedIn, 'GET /v1/projects': () => json(200, { items }), 'GET /v1/api-keys': () => json(200, { items: [] }) })
    renderApp('/dashboard')
    expect(await screen.findByRole('heading', { name: 'No projects yet' })).toBeInTheDocument()
    const nav = screen.getByRole('navigation', { name: 'Main' })
    await user.click(within(nav).getByRole('link', { name: 'API keys' }))
    expect(await screen.findByRole('heading', { name: 'API keys' })).toBeInTheDocument()
    items = [project]
    await user.click(within(nav).getByRole('link', { name: 'Projects' }))
    expect(await screen.findByRole('link', { name: 'go-api' })).toBeInTheDocument()
  })
})
