import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useState } from 'react'
import { describe, expect, it, vi } from 'vitest'
import { expectNoA11yViolations } from '@/test/axe'
import { Alert, Button, Card, CopyButton, Dialog, Input, Markdown, Sparkline, Table, ToastProvider, useToast } from '.'

describe('shared/ui accessibility', () => {
  it('Button, Input, Card, Table, Alert, Sparkline pass axe', async () => {
    const { container } = render(
      <main>
        <Card title="Settings" actions={<Button>Save</Button>}>
          <Input label="Email" type="email" hint="We never share it" error="Enter a valid email" />
          <Table caption="Keys">
            <thead>
              <tr>
                <th scope="col">Name</th>
              </tr>
            </thead>
            <tbody>
              <tr>
                <td>laptop</td>
              </tr>
            </tbody>
          </Table>
          <Alert tone="error" title="Failed">
            Try again
          </Alert>
          <Sparkline values={[40, 55, 70]} label="Score trend: 40, 55, 70" />
        </Card>
      </main>,
    )
    await expectNoA11yViolations(container)
    expect(screen.getByLabelText('Email')).toHaveAccessibleDescription('We never share it Enter a valid email')
    expect(screen.getByLabelText('Email')).toBeInvalid()
  })

  it('Toast announces in a live region', async () => {
    function Trigger() {
      const toast = useToast()
      return (
        <Button
          onClick={() => {
            toast.show('Key revoked')
          }}
        >
          Go
        </Button>
      )
    }
    render(
      <ToastProvider>
        <main>
          <Trigger />
        </main>
      </ToastProvider>,
    )
    await userEvent.click(screen.getByRole('button', { name: 'Go' }))
    expect(screen.getByRole('status')).toHaveTextContent('Key revoked')
    await expectNoA11yViolations()
  })
})

describe('Dialog', () => {
  function Harness({ onClose = () => {} }: { onClose?: () => void }) {
    const [open, setOpen] = useState(false)
    return (
      <main>
        <Button
          onClick={() => {
            setOpen(true)
          }}
        >
          Open
        </Button>
        {open && (
          <Dialog
            title="Revoke key?"
            description="The CLI using it stops uploading."
            onClose={() => {
              onClose()
              setOpen(false)
            }}
            footer={
              <>
                <Button variant="secondary">Cancel</Button>
                <Button variant="danger">Revoke</Button>
              </>
            }
          />
        )}
      </main>
    )
  }

  it('is labelled, focuses inside, traps Tab, closes on Escape, and restores focus', async () => {
    const user = userEvent.setup()
    const onClose = vi.fn()
    render(<Harness onClose={onClose} />)
    const opener = screen.getByRole('button', { name: 'Open' })
    await user.click(opener)

    const dialog = screen.getByRole('dialog', { name: 'Revoke key?' })
    expect(dialog).toHaveAccessibleDescription('The CLI using it stops uploading.')
    expect(screen.getByRole('button', { name: 'Cancel' })).toHaveFocus()
    await expectNoA11yViolations(dialog)

    await user.tab()
    expect(screen.getByRole('button', { name: 'Revoke' })).toHaveFocus()
    await user.tab()
    expect(screen.getByRole('button', { name: 'Cancel' })).toHaveFocus()
    await user.tab({ shift: true })
    expect(screen.getByRole('button', { name: 'Revoke' })).toHaveFocus()

    await user.keyboard('{Escape}')
    expect(onClose).toHaveBeenCalledOnce()
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
    expect(opener).toHaveFocus()
  })
})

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
})
