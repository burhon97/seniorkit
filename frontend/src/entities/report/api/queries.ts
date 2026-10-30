import { queryOptions } from '@tanstack/react-query'
import { api, unwrap } from '@/shared/api'
import { reportSchema } from '../model/schema'

export const reportKeys = {
  all: ['reports'] as const,
  detail: (id: string) => [...reportKeys.all, 'detail', id] as const,
}

export const reportQueries = {
  detail: (id: string) =>
    queryOptions({
      queryKey: reportKeys.detail(id),
      queryFn: async ({ signal }) =>
        reportSchema.parse(unwrap(await api.GET('/v1/reports/{id}', { params: { path: { id } }, signal }))),
      // A stored report never changes.
      staleTime: Infinity,
    }),
}
