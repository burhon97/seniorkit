import { createBrowserRouter, type RouteObject } from 'react-router'
import { LandingPage } from '@/pages/landing'
import { paths } from '@/shared/routes'
import { RouteError } from './ErrorBoundary'
import { RequireAuth, RootLayout } from './RootLayout'

// Every page but the landing page is code-split.
export const routes: RouteObject[] = [
  {
    element: <RootLayout />,
    errorElement: <RouteError />,
    children: [
      { path: paths.landing, element: <LandingPage /> },
      { path: paths.quickStart, lazy: async () => ({ Component: (await import('@/pages/quick-start')).QuickStartPage }) },
      { path: paths.login, lazy: async () => ({ Component: (await import('@/pages/login')).LoginPage }) },
      { path: paths.authCallback, lazy: async () => ({ Component: (await import('@/pages/auth-callback')).AuthCallbackPage }) },
      {
        element: <RequireAuth />,
        children: [
          { path: paths.dashboard, lazy: async () => ({ Component: (await import('@/pages/dashboard')).DashboardPage }) },
          { path: paths.reportPattern, lazy: async () => ({ Component: (await import('@/pages/report-detail')).ReportDetailPage }) },
          { path: paths.apiKeys, lazy: async () => ({ Component: (await import('@/pages/api-keys')).ApiKeysPage }) },
        ],
      },
      { path: '*', lazy: async () => ({ Component: (await import('@/pages/not-found')).NotFoundPage }) },
    ],
  },
]

export const createRouter = () => createBrowserRouter(routes)
