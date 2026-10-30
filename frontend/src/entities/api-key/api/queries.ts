import { queryOptions } from '@tanstack/react-query'
import { api, unwrap } from '@/shared/api'
import { apiKeyListSchema } from '../model/schema'

export const apiKeyKeys = {
  all: ['api-keys'] as const,
  list: () => [...apiKeyKeys.all, 'list'] as const,
}

export const apiKeyQueries = {
  list: () =>
    queryOptions({
      queryKey: apiKeyKeys.list(),
      queryFn: async ({ signal }) => apiKeyListSchema.parse(unwrap(await api.GET('/v1/api-keys', { signal }))).items,
    }),
}
