import { render } from '@testing-library/react'
import { createMemoryRouter, RouterProvider, type RouteObject } from 'react-router'
import { routes as appRoutes } from '@/app/router'

/** Renders the real app (layout and router) at a URL. */
export function renderApp(url: string, { routes = appRoutes }: { routes?: RouteObject[] } = {}) {
  const router = createMemoryRouter(routes, { initialEntries: [url] })
  const view = render(<RouterProvider router={router} />)
  return { ...view, router, location: () => router.state.location }
}
