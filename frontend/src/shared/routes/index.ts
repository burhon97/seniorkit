/** Route paths, shared so links and the router cannot drift apart. */
export const paths = {
  landing: '/',
  doc: (slug: string) => `/docs/${encodeURIComponent(slug)}`,
  docPattern: '/docs/:slug',
} as const

/** The repository, for "view source" and "edit this page" links. */
export const repo = {
  url: 'https://github.com/burhon97/senior-kit',
  /** A file or folder in the repository on GitHub, at main. */
  file: (path: string) => `https://github.com/burhon97/senior-kit/${path.endsWith('/') ? 'tree' : 'blob'}/main/${path}`,
} as const
