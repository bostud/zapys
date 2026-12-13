import type { UseQueryResult } from '@tanstack/react-query'
import type { ReactNode } from 'react'
import { NetworkError } from '../api/client'
import { ErrorState, Loading, Offline } from './states'

/** The parts of a (possibly infinite) query result QueryView needs. */
type QueryLike<T> = Pick<
  UseQueryResult<T>,
  'fetchStatus' | 'isError' | 'error' | 'isPending' | 'refetch'
> & {
  data: T | undefined
}

type Props<T> = {
  query: QueryLike<T>
  children: (data: T) => ReactNode
}

/**
 * Renders a query's data, or its loading, offline or error state. While a
 * refetch waits for the network, cached data is hidden instead of being
 * shown as current.
 */
export function QueryView<T>({ query, children }: Props<T>) {
  const retry = () => void query.refetch()
  if (query.fetchStatus === 'paused') return <Offline onRetry={retry} />
  if (query.isError) {
    return query.error instanceof NetworkError ? (
      <Offline onRetry={retry} />
    ) : (
      <ErrorState onRetry={retry} />
    )
  }
  if (query.isPending) return <Loading />
  return <>{children(query.data as T)}</>
}
