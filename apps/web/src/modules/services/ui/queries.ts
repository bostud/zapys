import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import type { ServicesQuery } from '../application/ports'
import type { Service, ServiceInput } from '../domain/service'
import { fetchServicesApi as api } from '../infrastructure/fetchServicesApi'
import { useAnalytics } from '../../analytics/ui/analyticsContext'

export const servicesKeys = {
  all: ['services'] as const,
  list: (q: ServicesQuery) => ['services', 'list', q] as const,
  one: (id: string) => ['services', 'one', id] as const,
}

export function useServicesList(q: ServicesQuery) {
  return useQuery({
    queryKey: servicesKeys.list(q),
    queryFn: () => api.list(q),
    // While another period or filter loads, keep showing the previous rows.
    placeholderData: keepPreviousData,
  })
}

export function useService(id: string) {
  return useQuery({ queryKey: servicesKeys.one(id), queryFn: () => api.get(id) })
}

export function useSaveService(id?: string) {
  const client = useQueryClient()
  const analytics = useAnalytics()
  return useMutation({
    mutationFn: (input: ServiceInput) => (id ? api.update(id, input) : api.create(input)),
    onSuccess: () => {
      if (!id) analytics.event('service_created')
      return client.invalidateQueries({ queryKey: servicesKeys.all })
    },
  })
}

export function useSetActive(id: string) {
  const client = useQueryClient()
  return useMutation({
    mutationFn: (active: boolean) => api.setActive(id, active),
    onSuccess: (service: Service) => {
      client.setQueryData(servicesKeys.one(id), service)
      return client.invalidateQueries({ queryKey: servicesKeys.all })
    },
  })
}
