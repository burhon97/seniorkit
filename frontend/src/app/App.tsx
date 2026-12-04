import { useState } from 'react'
import { RouterProvider } from 'react-router'
import { ErrorBoundary } from './ErrorBoundary'
import { createRouter } from './router'

export function App() {
  const [router] = useState(createRouter)
  return (
    <ErrorBoundary>
      <RouterProvider router={router} />
    </ErrorBoundary>
  )
}
