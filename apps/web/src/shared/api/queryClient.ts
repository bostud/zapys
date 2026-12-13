import { QueryClient } from '@tanstack/react-query'
import { ApiError } from './client'

type Options = { retry?: boolean }

/**
 * Server state for the workspace (workspace spec, "Офлайн-стан розділу"):
 * in-memory only, never persisted; queries pause while the browser is
 * offline and refetch when it comes back. Client errors (4xx) are final.
 */
export function createQueryClient({ retry = true }: Options = {}): QueryClient {
  return new QueryClient({
    defaultOptions: {
      queries: {
        networkMode: 'online',
        staleTime: 30_000,
        refetchOnReconnect: true,
        retry: retry
          ? (failures, err) => failures < 1 && !(err instanceof ApiError && err.status < 500)
          : false,
      },
      mutations: { networkMode: 'online', retry: false },
    },
  })
}
