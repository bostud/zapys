import {
  keepPreviousData,
  type QueryClient,
  useMutation,
  useQuery,
  useQueryClient,
} from '@tanstack/react-query'
import { peopleKeys } from '../../people/ui/queries'
import { storageKeys } from '../../storage/ui/queries'
import type { SalesQuery } from '../application/ports'
import type { Sale, SaleInput } from '../domain/sale'
import { fetchSalesApi as api } from '../infrastructure/fetchSalesApi'
import { useAnalytics } from '../../analytics/ui/analyticsContext'

export const salesKeys = {
  all: ['sales'] as const,
  list: (q: SalesQuery) => ['sales', 'list', q] as const,
  one: (id: string) => ['sales', 'one', id] as const,
}

export function useSalesList(q: SalesQuery) {
  return useQuery({
    queryKey: salesKeys.list(q),
    queryFn: () => api.list(q),
    placeholderData: keepPreviousData,
  })
}

export function useSale(id: string) {
  return useQuery({ queryKey: salesKeys.one(id), queryFn: () => api.get(id) })
}

// A sale changes stock and the buyer's activity too.
function changed(client: QueryClient, sale: Sale) {
  client.setQueryData(salesKeys.one(sale.id), sale)
  return Promise.all(
    [salesKeys.all, storageKeys.all, peopleKeys.all].map((queryKey) =>
      client.invalidateQueries({ queryKey }),
    ),
  )
}

export function useCreateSale() {
  const client = useQueryClient()
  const analytics = useAnalytics()
  return useMutation({
    mutationFn: (input: SaleInput) => api.create(input),
    onSuccess: (sale) => {
      analytics.event('sale_created')
      return changed(client, sale)
    },
  })
}

export function useCancelSale(id: string) {
  const client = useQueryClient()
  return useMutation({
    mutationFn: () => api.cancel(id),
    onSuccess: (sale) => changed(client, sale),
  })
}
