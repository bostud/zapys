import { QueryClientProvider } from '@tanstack/react-query'
import { act, renderHook, waitFor } from '@testing-library/react'
import type { ReactNode } from 'react'
import { describe, expect, it } from 'vitest'
import { createQueryClient } from '../../../shared/api/queryClient'
import type { SummaryPeriod } from '../domain/summary'
import { useCalendarSummary, useCreateRecord } from './queries'
import { fakeCalendarApi, summaryOf } from './testKit'

const week = summaryOf(
  { period: 'week', from: '2026-05-11T00:00:00+03:00', to: '2026-05-18T00:00:00+03:00' },
  { records: { finished: 2, upcoming: 2 } },
)
const month = summaryOf(
  { period: 'month', from: '2026-05-01T00:00:00+03:00', to: '2026-06-01T00:00:00+03:00' },
  { records: { finished: 5, upcoming: 9 } },
)

function wrapper({ children }: { children: ReactNode }) {
  return (
    <QueryClientProvider client={createQueryClient({ retry: false })}>
      {children}
    </QueryClientProvider>
  )
}

const summaryRequests = (api: ReturnType<typeof fakeCalendarApi>) =>
  api.requests.filter((r) => r.url.pathname === '/api/calendar/summary')

describe('useCalendarSummary', () => {
  it('refetches after a record is created (home-dashboard «Новий запис»)', async () => {
    const api = fakeCalendarApi([], undefined, { week })
    const { result } = renderHook(
      () => ({ summary: useCalendarSummary('week'), create: useCreateRecord() }),
      { wrapper },
    )
    await waitFor(() => expect(result.current.summary.data).toEqual(week))
    expect(summaryRequests(api)).toHaveLength(1)

    await act(() =>
      result.current.create.mutateAsync({
        personId: 'p1',
        serviceId: 's1',
        startsAt: '2026-05-15T10:00:00+03:00',
      }),
    )
    await waitFor(() => expect(summaryRequests(api)).toHaveLength(2))
  })

  it('asks for the new period and keeps the previous numbers while it loads', async () => {
    const api = fakeCalendarApi([], undefined, { week, month })
    const { result, rerender } = renderHook(
      ({ period }: { period: SummaryPeriod }) => useCalendarSummary(period),
      { wrapper, initialProps: { period: 'week' } },
    )
    await waitFor(() => expect(result.current.data).toEqual(week))

    rerender({ period: 'month' })
    expect(result.current.data).toEqual(week)
    expect(result.current.isPlaceholderData).toBe(true)
    await waitFor(() => expect(result.current.data).toEqual(month))
    expect(summaryRequests(api).map((r) => r.url.searchParams.get('period'))).toEqual([
      'week',
      'month',
    ])
  })
})
