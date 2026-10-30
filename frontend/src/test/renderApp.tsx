import { QueryClient } from '@tanstack/react-query'
import { render } from '@testing-library/react'
import { createMemoryRouter, RouterProvider, type RouteObject } from 'react-router'
import { AppProviders } from '@/app/AppProviders'
import { routes as appRoutes } from '@/app/router'

/** Renders the real app (providers, router, guards) at a URL against the fake API. */
export function renderApp(url: string, { routes = appRoutes }: { routes?: RouteObject[] } = {}) {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false, staleTime: Infinity } } })
  const router = createMemoryRouter(routes, { initialEntries: [url] })
  const view = render(
    <AppProviders client={client}>
      <RouterProvider router={router} />
    </AppProviders>,
  )
  return { ...view, router, client, location: () => router.state.location }
}
