import {
  keepPreviousData,
  useInfiniteQuery,
  useMutation,
  useQuery,
  useQueryClient,
} from '@tanstack/react-query'
import type { PersonCard, PersonInput } from '../domain/person'
import { fetchPeopleApi as api } from '../infrastructure/fetchPeopleApi'
import { useAnalytics } from '../../analytics/ui/analyticsContext'

export const peopleKeys = {
  all: ['people'] as const,
  list: (q: string, archived: boolean) => ['people', 'list', { q, archived }] as const,
  pick: (q: string) => ['people', 'pick', q] as const,
  card: (id: string) => ['people', 'card', id] as const,
}

export function usePeopleList(q: string, archived: boolean) {
  return useInfiniteQuery({
    queryKey: peopleKeys.list(q, archived),
    queryFn: ({ pageParam }) => api.list({ q, archived, cursor: pageParam }),
    initialPageParam: null as string | null,
    getNextPageParam: (last) => last.nextCursor,
    // While a new search loads, keep showing the previous results.
    placeholderData: keepPreviousData,
  })
}

/** Active people matching q, for pickers. */
export function usePeopleSearch(q: string, enabled: boolean) {
  return useQuery({
    queryKey: peopleKeys.pick(q),
    queryFn: () => api.list({ q }),
    enabled,
  })
}

export function usePerson(id: string) {
  return useQuery({ queryKey: peopleKeys.card(id), queryFn: () => api.get(id) })
}

export function useSavePerson(id?: string) {
  const client = useQueryClient()
  const analytics = useAnalytics()
  return useMutation({
    mutationFn: (input: PersonInput) => (id ? api.update(id, input) : api.create(input)),
    onSuccess: () => {
      if (!id) analytics.event('person_created')
      return client.invalidateQueries({ queryKey: peopleKeys.all })
    },
  })
}

export function useSetArchived(id: string) {
  const client = useQueryClient()
  return useMutation({
    mutationFn: (archived: boolean) => (archived ? api.archive(id) : api.restore(id)),
    onSuccess: (person) => {
      client.setQueryData<PersonCard>(peopleKeys.card(id), (card) =>
        card ? { ...card, archived: person.archived } : card,
      )
      return client.invalidateQueries({ queryKey: peopleKeys.all, refetchType: 'none' })
    },
  })
}
