import { useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { useNavigate } from 'react-router'
import { api, endSession } from '@/shared/api'
import { paths } from '@/shared/routes'
import { Button } from '@/shared/ui'

/** Revokes the session server-side, then forgets the token and every cached response. */
export function LogoutButton() {
  const queryClient = useQueryClient()
  const navigate = useNavigate()
  const [busy, setBusy] = useState(false)
  const logout = async () => {
    setBusy(true)
    try {
      await api.POST('/v1/auth/logout')
    } catch {
      // Signing out locally still matters when the API is unreachable.
    }
    endSession()
    queryClient.clear()
    void navigate(paths.login, { replace: true })
  }
  return (
    <Button variant="ghost" busy={busy} onClick={() => void logout()}>
      Sign out
    </Button>
  )
}
