import { render, screen } from '@testing-library/react'
import { createMemoryRouter, RouterProvider } from 'react-router'
import { describe, expect, it } from 'vitest'
import { AppProviders } from './AppProviders'
import { routes } from './router'

describe('app shell', () => {
  it('renders the home page at /', () => {
    const router = createMemoryRouter(routes, { initialEntries: ['/'] })
    render(
      <AppProviders>
        <RouterProvider router={router} />
      </AppProviders>,
    )
    expect(screen.getByRole('heading', { level: 1, name: 'SeniorKit' })).toBeInTheDocument()
  })
})
