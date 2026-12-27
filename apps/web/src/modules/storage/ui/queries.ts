import {
  keepPreviousData,
  type QueryClient,
  useMutation,
  useQuery,
  useQueryClient,
} from '@tanstack/react-query'
import type { StorageQuery } from '../application/ports'
import type { Item, ItemInput, ReceiptInput, WriteOffInput } from '../domain/item'
import { fetchStorageApi as api } from '../infrastructure/fetchStorageApi'
import { useAnalytics } from '../../analytics/ui/analyticsContext'

export const storageKeys = {
  all: ['storage'] as const,
  list: (q: StorageQuery) => ['storage', 'list', q] as const,
  one: (id: string) => ['storage', 'one', id] as const,
  movements: (id: string) => ['storage', 'movements', id] as const,
}

export function useStorageList(q: StorageQuery) {
  return useQuery({
    queryKey: storageKeys.list(q),
    queryFn: () => api.list(q),
    // While another filter or period loads, keep showing the previous rows.
    placeholderData: keepPreviousData,
  })
}

export function useItem(id: string) {
  return useQuery({ queryKey: storageKeys.one(id), queryFn: () => api.get(id) })
}

export function useMovements(id: string) {
  return useQuery({ queryKey: storageKeys.movements(id), queryFn: () => api.movements(id) })
}

function saved(client: QueryClient, item: Item) {
  client.setQueryData(storageKeys.one(item.id), item)
  return client.invalidateQueries({ queryKey: storageKeys.all })
}

export function useSaveItem(id?: string) {
  const client = useQueryClient()
  const analytics = useAnalytics()
  return useMutation({
    mutationFn: (input: ItemInput) => (id ? api.update(id, input) : api.create(input)),
    onSuccess: (item) => {
      if (!id) analytics.event('storage_item_created')
      return saved(client, item)
    },
  })
}

export function useReceive(id: string) {
  const client = useQueryClient()
  return useMutation({
    mutationFn: (input: ReceiptInput) => api.receive(id, input),
    onSuccess: (item) => saved(client, item),
  })
}

export function useWriteOff(id: string) {
  const client = useQueryClient()
  return useMutation({
    mutationFn: (input: WriteOffInput) => api.writeOff(id, input),
    onSuccess: (item) => saved(client, item),
  })
}

export function useSetArchived(id: string) {
  const client = useQueryClient()
  return useMutation({
    mutationFn: (archived: boolean) => api.setArchived(id, archived),
    onSuccess: (item) => saved(client, item),
  })
}
