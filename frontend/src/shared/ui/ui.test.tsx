import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router'
import { describe, expect, it, vi } from 'vitest'
import { expectNoA11yViolations } from '@/test/axe'
import { Alert, CopyButton, Markdown } from '.'

describe('CopyButton', () => {
  it('copies and announces it', async () => {
    const user = userEvent.setup()
    const writeText = vi.spyOn(navigator.clipboard, 'writeText').mockResolvedValue()
    render(<CopyButton text="seniorkit init" />)
    await user.click(screen.getByRole('button', { name: /copy/i }))
    expect(writeText).toHaveBeenCalledWith('seniorkit init')
    expect(await screen.findByText('Copied to clipboard')).toBeInTheDocument()
  })
})

describe('Alert', () => {
  it('announces errors as alerts', () => {
    render(<Alert tone="error">Failed</Alert>)
    expect(screen.getByRole('alert')).toHaveTextContent('Failed')
  })
})

describe('Markdown', () => {
  it('renders HTML in the source as text and drops unsafe links', () => {
    const { container } = render(
      <Markdown source={'# Hi\n\n<img src=x onerror="alert(1)"> [bad](javascript:alert(1)) [good](https://example.test)'} />,
    )
    expect(container.querySelector('img')).toBeNull()
    expect(screen.getByText(/<img src=x onerror="alert\(1\)">/)).toBeInTheDocument()
    expect(screen.getAllByRole('link')).toHaveLength(1)
    expect(screen.getByRole('link', { name: 'good' })).toHaveAttribute('rel', 'noopener noreferrer')
  })

  it('renders tables and heading anchors, accessibly', async () => {
    const { container } = render(
      <main>
        <Markdown source={'# Doc\n\n## Audit checks\n\n| Check | Fix |\n|---|---|\n| `a \\| b` | Do **this** |\n'} />
      </main>,
    )
    expect(screen.getByRole('heading', { name: 'Audit checks' })).toHaveAttribute('id', 'audit-checks')
    expect(screen.getByRole('columnheader', { name: 'Check' })).toBeInTheDocument()
    expect(screen.getByRole('cell', { name: 'a | b' })).toBeInTheDocument()
    await expectNoA11yViolations(container)
  })

  it('routes resolved links inside the site and re-checks external ones', () => {
    render(
      <MemoryRouter>
        <Markdown
          source={'[ci](ci.md) [file](../go.mod) [evil](x.md)'}
          resolveHref={(href) => (href === 'ci.md' ? { to: '/docs/ci' } : href === 'x.md' ? { href: 'javascript:alert(1)' } : null)}
        />
      </MemoryRouter>,
    )
    expect(screen.getByRole('link', { name: 'ci' })).toHaveAttribute('href', '/docs/ci')
    expect(screen.queryByRole('link', { name: 'file' })).toBeNull()
    expect(screen.queryByRole('link', { name: 'evil' })).toBeNull()
  })
})
