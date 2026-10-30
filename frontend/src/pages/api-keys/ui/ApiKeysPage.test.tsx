import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import { expectNoA11yViolations } from '@/test/axe'
import { json, mockApi, noContent, session } from '@/test/mockApi'
import { renderApp } from '@/test/renderApp'

const plaintext = `sk_live_${'Zx9'.repeat(14)}q`
type Key = { id: string; name: string; prefix: string; createdAt: string; lastUsedAt?: string; revokedAt?: string }
const laptop: Key = { id: '44444444-4444-4444-8444-444444444444', name: 'laptop', prefix: 'sk_live_Ab12', createdAt: '2026-10-01T10:00:00Z', lastUsedAt: '2026-10-30T09:00:00Z' }

function serve() {
  let keys: Key[] = [laptop]
  return mockApi({
    'POST /v1/auth/refresh': () => json(200, session()),
    'GET /v1/api-keys': () => json(200, { items: keys }),
    'POST /v1/api-keys': async (req) => {
      const { name } = (await req.json()) as { name: string }
      const created: Key = { id: '55555555-5555-4555-8555-555555555555', name, prefix: plaintext.slice(0, 12), createdAt: '2026-10-30T12:00:00Z' }
      keys = [created, ...keys]
      return json(201, { ...created, key: plaintext })
    },
    'DELETE /v1/api-keys/:id': (_, { id }) => {
      keys = keys.map((k) => (k.id === id ? { ...k, revokedAt: '2026-10-30T12:05:00Z' } : k))
      return noContent()
    },
  })
}

describe('API keys page', () => {
  it('lists keys by name and prefix, accessibly', async () => {
    serve()
    renderApp('/api-keys')
    const row = (await screen.findByRole('rowheader', { name: 'laptop' })).closest('tr')
    expect(row).not.toBeNull()
    expect(within(row as HTMLElement).getByText('sk_live_Ab12…')).toBeInTheDocument()
    await expectNoA11yViolations()
  })

  it('shows a new key once, then keeps it nowhere', async () => {
    const user = userEvent.setup()
    const writeText = vi.spyOn(navigator.clipboard, 'writeText').mockResolvedValue()
    const api = serve()
    const app = renderApp('/api-keys')
    await screen.findByRole('rowheader', { name: 'laptop' })

    await user.click(screen.getByRole('button', { name: 'Create API key' }))
    const form = screen.getByRole('dialog', { name: 'Create an API key' })
    expect(within(form).getByLabelText('Name')).toHaveFocus()
    await user.click(within(form).getByRole('button', { name: 'Create key' }))
    expect(within(form).getByLabelText('Name')).toHaveAccessibleDescription('Enter a name of 1 to 100 characters.')
    expect(api.count('POST', '/v1/api-keys')).toBe(0)

    await user.type(within(form).getByLabelText('Name'), 'ci')
    await user.click(within(form).getByRole('button', { name: 'Create key' }))
    const shown = await screen.findByRole('dialog', { name: 'Copy your new API key' })
    expect(within(shown).getByText(plaintext)).toBeInTheDocument()
    await expectNoA11yViolations(shown)
    await user.click(within(shown).getByRole('button', { name: 'Copy key' }))
    expect(writeText).toHaveBeenCalledWith(plaintext)

    await user.click(within(shown).getByRole('button', { name: 'Done' }))
    expect(await screen.findByRole('rowheader', { name: 'ci' })).toBeInTheDocument()
    expect(document.body.textContent).not.toContain(plaintext)
    await waitFor(() => {
      expect(app.client.getMutationCache().getAll()).toHaveLength(0)
    })
    expect(JSON.stringify(app.client.getQueryCache().getAll().map((q) => q.state.data))).not.toContain(plaintext)
  })

  it('revokes a key only after confirming', async () => {
    const user = userEvent.setup()
    const api = serve()
    renderApp('/api-keys')
    await user.click(await screen.findByRole('button', { name: 'Revoke laptop' }))
    const confirm = screen.getByRole('dialog', { name: 'Revoke “laptop”?' })
    expect(within(confirm).getByRole('button', { name: 'Cancel' })).toHaveFocus()
    await user.click(within(confirm).getByRole('button', { name: 'Cancel' }))
    expect(api.count('DELETE', `/v1/api-keys/${laptop.id}`)).toBe(0)

    await user.click(screen.getByRole('button', { name: 'Revoke laptop' }))
    await user.click(within(screen.getByRole('dialog')).getByRole('button', { name: 'Revoke key' }))
    expect(await screen.findByText('Revoked “laptop”.')).toBeInTheDocument()
    expect(api.count('DELETE', `/v1/api-keys/${laptop.id}`)).toBe(1)
    const row = screen.getByRole('rowheader', { name: 'laptop' }).closest('tr') as HTMLElement
    expect(await within(row).findByText('Revoked')).toBeInTheDocument()
  })
})
