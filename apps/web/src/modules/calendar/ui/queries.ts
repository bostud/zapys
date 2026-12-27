import {
  keepPreviousData,
  type QueryClient,
  useMutation,
  useQuery,
  useQueryClient,
} from '@tanstack/react-query'
import type { ComparisonQuery } from '../application/ports'
import type { CalendarRecord, RecordInput } from '../domain/record'
import type { SummaryPeriod } from '../domain/summary'
import { fetchCalendarApi as api } from '../infrastructure/fetchCalendarApi'
import { useAnalytics } from '../../analytics/ui/analyticsContext'

export const calendarKeys = {
  all: ['calendar'] as const,
  records: ['calendar', 'records'] as const,
  range: (from: string, to: string) => ['calendar', 'records', from, to] as const,
  comparison: (q: ComparisonQuery) => ['calendar', 'comparison', q] as const,
  summary: (period: SummaryPeriod) => ['calendar', 'summary', period] as const,
}

/** Records of the visible range; the previous range stays shown while the next loads. */
export function useRecords(range: { from: string; to: string } | null) {
  return useQuery({
    queryKey: calendarKeys.range(range?.from ?? '', range?.to ?? ''),
    queryFn: () => api.records(range!.from, range!.to),
    enabled: range !== null,
    placeholderData: keepPreviousData,
  })
}

// Records changed: visits, stats of people and services change too.
function invalidate(client: QueryClient) {
  return Promise.all([
    client.invalidateQueries({ queryKey: calendarKeys.all }),
    client.invalidateQueries({ queryKey: ['people'] }),
    client.invalidateQueries({ queryKey: ['services'] }),
  ])
}

export function useCreateRecord() {
  const client = useQueryClient()
  const analytics = useAnalytics()
  return useMutation({
    mutationFn: (input: RecordInput) => api.create(input),
    onSuccess: () => {
      analytics.event('record_created')
      return invalidate(client)
    },
  })
}

type Snapshot = [readonly unknown[], CalendarRecord[] | undefined][]

/**
 * Edits a record and shows the change at once; a failed save puts the
 * previous values back (calendar spec «Помилка збереження»).
 */
export function useUpdateRecord(id: string) {
  const client = useQueryClient()
  return useMutation<
    CalendarRecord,
    Error,
    { input: Partial<RecordInput>; preview: CalendarRecord },
    Snapshot
  >({
    mutationFn: ({ input }) => api.update(id, input),
    onMutate: async ({ preview }) => {
      await client.cancelQueries({ queryKey: calendarKeys.records })
      const snapshot = client.getQueriesData<CalendarRecord[]>({ queryKey: calendarKeys.records })
      client.setQueriesData<CalendarRecord[]>({ queryKey: calendarKeys.records }, (list) =>
        list?.map((r) => (r.id === id ? preview : r)),
      )
      return snapshot
    },
    onError: (_err, _vars, snapshot) => {
      for (const [key, data] of snapshot ?? []) client.setQueryData(key, data)
    },
    onSuccess: () => invalidate(client),
  })
}

export function useRecordAction(id: string) {
  const client = useQueryClient()
  return useMutation({
    mutationFn: async (action: 'cancel' | 'restore' | 'remove'): Promise<void> => {
      if (action === 'remove') return api.remove(id)
      await (action === 'cancel' ? api.cancel(id) : api.restore(id))
    },
    onSuccess: () => invalidate(client),
  })
}

export function useComparison(q: ComparisonQuery) {
  return useQuery({
    queryKey: calendarKeys.comparison(q),
    queryFn: () => api.comparison(q),
    placeholderData: keepPreviousData,
  })
}

/**
 * Summary of the current day, week or month; under calendarKeys.all, so
 * record changes refresh it. The previous period stays shown while the next
 * one loads.
 */
export function useCalendarSummary(period: SummaryPeriod) {
  return useQuery({
    queryKey: calendarKeys.summary(period),
    queryFn: () => api.summary(period),
    placeholderData: keepPreviousData,
  })
}
