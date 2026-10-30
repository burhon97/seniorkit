import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { apiKeyKeys, type ApiKey } from '@/entities/api-key'
import { api, errorMessage, expectOk } from '@/shared/api'
import { Alert, Button, Dialog, useToast } from '@/shared/ui'

/** Revokes a key after a confirmation dialog. */
export function RevokeApiKeyButton({ apiKey }: { apiKey: Pick<ApiKey, 'id' | 'name' | 'prefix'> }) {
  const queryClient = useQueryClient()
  const toast = useToast()
  const [open, setOpen] = useState(false)
  const mutation = useMutation({
    mutationFn: async () => {
      expectOk(await api.DELETE('/v1/api-keys/{id}', { params: { path: { id: apiKey.id } } }))
    },
    onSuccess: async () => {
      setOpen(false)
      toast.show(`Revoked “${apiKey.name}”.`)
      await queryClient.invalidateQueries({ queryKey: apiKeyKeys.all })
    },
  })
  const close = () => {
    mutation.reset()
    setOpen(false)
  }
  return (
    <>
      <Button
        variant="secondary"
        aria-label={`Revoke ${apiKey.name}`}
        onClick={() => {
          setOpen(true)
        }}
      >
        Revoke
      </Button>
      {open && (
        <Dialog
          title={`Revoke “${apiKey.name}”?`}
          description={`Uploads using ${apiKey.prefix}… will be rejected immediately. This cannot be undone.`}
          onClose={close}
          footer={
            <>
              <Button variant="secondary" onClick={close} data-autofocus>
                Cancel
              </Button>
              <Button
                variant="danger"
                busy={mutation.isPending}
                onClick={() => {
                  mutation.mutate()
                }}
              >
                Revoke key
              </Button>
            </>
          }
        >
          {mutation.error && <Alert tone="error">{errorMessage(mutation.error)}</Alert>}
        </Dialog>
      )}
    </>
  )
}
