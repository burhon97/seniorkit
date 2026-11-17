import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useState, type SubmitEvent } from 'react'
import { apiKeyKeys, createdApiKeySchema } from '@/entities/api-key'
import { api, errorMessage, unwrap } from '@/shared/api'
import { Alert, Button, CopyButton, Dialog, Input } from '@/shared/ui'

/**
 * Creates a CLI key and shows the plaintext exactly once. The key lives only in
 * this component's mutation state: the mutation is never cached (gcTime 0) and
 * is reset when the dialog closes, and the list query is refetched instead of
 * being written from this response.
 */
export function CreateApiKeyButton() {
  const queryClient = useQueryClient()
  const [open, setOpen] = useState(false)
  const [nameError, setNameError] = useState<string>()
  const mutation = useMutation({
    gcTime: 0,
    mutationFn: async (name: string) => createdApiKeySchema.parse(unwrap(await api.POST('/v1/api-keys', { body: { name } }))),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: apiKeyKeys.all }),
  })

  const close = () => {
    mutation.reset()
    setNameError(undefined)
    setOpen(false)
  }

  const submit = (e: SubmitEvent<HTMLFormElement>) => {
    e.preventDefault()
    const raw = new FormData(e.currentTarget).get('name')
    const name = typeof raw === 'string' ? raw.trim() : ''
    if (name.length === 0 || name.length > 100) {
      setNameError('Enter a name of 1 to 100 characters.')
      return
    }
    setNameError(undefined)
    mutation.mutate(name)
  }

  const created = mutation.data
  return (
    <>
      <Button
        onClick={() => {
          setOpen(true)
        }}
      >
        Create API key
      </Button>
      {open && !created && (
        <Dialog title="Create an API key" description="The CLI uses this key to upload audit reports. It cannot read anything." onClose={close}>
          <form onSubmit={submit} noValidate>
            {mutation.error && <Alert tone="error">{errorMessage(mutation.error)}</Alert>}
            <Input label="Name" name="name" placeholder="e.g. laptop or ci" maxLength={100} required error={nameError} data-autofocus />
            <div className="sk-dialog__footer">
              <Button variant="secondary" onClick={close}>
                Cancel
              </Button>
              <Button type="submit" busy={mutation.isPending}>
                Create key
              </Button>
            </div>
          </form>
        </Dialog>
      )}
      {open && created && (
        <Dialog
          title="Copy your new API key"
          description="This is the only time the key is shown. Store it in your password manager or run seniorkit login now."
          onClose={close}
          footer={
            <Button onClick={close} data-autofocus>
              Done
            </Button>
          }
        >
          <div className="sk-codeblock">
            <pre tabIndex={0}>
              <code aria-label={`API key ${created.name}`}>{created.key}</code>
            </pre>
            <CopyButton text={created.key} label="Copy key" />
          </div>
          <Alert tone="info">Anyone with this key can upload reports to your account. Revoke it if it leaks.</Alert>
        </Dialog>
      )}
    </>
  )
}
