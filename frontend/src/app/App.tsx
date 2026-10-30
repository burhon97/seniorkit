import { useState } from 'react'
import { RouterProvider } from 'react-router'
import { AppProviders } from './AppProviders'
import { ErrorBoundary } from './ErrorBoundary'
import { createRouter } from './router'

export function App() {
  const [router] = useState(createRouter)
  return (
    <ErrorBoundary>
      <AppProviders>
        <RouterProvider router={router} />
      </AppProviders>
    </ErrorBoundary>
  )
}
