import { createBrowserRouter, type RouteObject } from 'react-router'
import { LandingPage } from '@/pages/landing'
import { paths } from '@/shared/routes'
import { Loading } from '@/shared/ui'
import { RouteError } from './ErrorBoundary'
import { RootLayout } from './RootLayout'

// Every page but the landing page is code-split, and each doc is its own chunk.
export const routes: RouteObject[] = [
  {
    element: <RootLayout />,
    errorElement: <RouteError />,
    hydrateFallbackElement: <Loading />,
    children: [
      { path: paths.landing, element: <LandingPage /> },
      {
        path: paths.docPattern,
        lazy: async () => {
          const { DocPage, docLoader } = await import('@/pages/docs')
          return { Component: DocPage, loader: docLoader }
        },
      },
      { path: '*', lazy: async () => ({ Component: (await import('@/pages/not-found')).NotFoundPage }) },
    ],
  },
]

/** The site may be served under a path (GitHub Pages serves it at /<repository name>/). */
export const basename = import.meta.env.BASE_URL.replace(/\/$/, '') || '/'

export const createRouter = () => createBrowserRouter(routes, { basename })
