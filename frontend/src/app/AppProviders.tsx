import { QueryClientProvider, type QueryClient } from '@tanstack/react-query'
import { useEffect, useState, type ReactNode } from 'react'
import { ensureSession, getSessionState, subscribeSession } from '@/shared/api'
import { ToastProvider } from '@/shared/ui'
import { createQueryClient } from './queryClient'

export function AppProviders({ children, client }: { children: ReactNode; client?: QueryClient }) {
  const [queryClient] = useState(() => client ?? createQueryClient())

  useEffect(() => {
    void ensureSession()
    // A session that ends (logout, or a failed refresh) takes its cached data with it.
    let wasSignedIn = getSessionState().status === 'authenticated'
    return subscribeSession(() => {
      const signedIn = getSessionState().status === 'authenticated'
      if (wasSignedIn && !signedIn) queryClient.clear()
      wasSignedIn = signedIn
    })
  }, [queryClient])

  return (
    <QueryClientProvider client={queryClient}>
      <ToastProvider>{children}</ToastProvider>
    </QueryClientProvider>
  )
}
