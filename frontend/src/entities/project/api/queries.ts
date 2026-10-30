import { queryOptions } from '@tanstack/react-query'
import { api, unwrap } from '@/shared/api'
import { projectListSchema } from '../model/schema'

export const projectKeys = {
  all: ['projects'] as const,
  list: () => [...projectKeys.all, 'list'] as const,
}

export const projectQueries = {
  list: () =>
    queryOptions({
      queryKey: projectKeys.list(),
      queryFn: async ({ signal }) => projectListSchema.parse(unwrap(await api.GET('/v1/projects', { signal }))).items,
      // Uploads arrive from the CLI, outside this app, so refetch whenever the
      // list is shown (cached rows still render at once).
      staleTime: 0,
    }),
}
