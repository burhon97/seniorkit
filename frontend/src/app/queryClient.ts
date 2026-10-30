import { QueryClient } from '@tanstack/react-query'
import { isApiError } from '@/shared/api'

export function createQueryClient() {
  return new QueryClient({
    defaultOptions: {
      queries: {
        staleTime: 30_000,
        // Client errors (404, 401, 422) will not change on retry.
        retry: (count, err) => count < 1 && !(isApiError(err) && err.status < 500),
      },
    },
  })
}
