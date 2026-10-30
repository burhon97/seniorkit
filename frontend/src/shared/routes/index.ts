/** Route paths, shared so links and the router cannot drift apart. */
export const paths = {
  landing: '/',
  quickStart: '/quick-start',
  login: '/login',
  authCallback: '/auth/callback',
  dashboard: '/dashboard',
  apiKeys: '/api-keys',
  report: (id: string) => `/reports/${encodeURIComponent(id)}`,
  reportPattern: '/reports/:reportId',
} as const
