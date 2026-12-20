import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import { apiUrl, server } from '../../../test/msw'
import type { CalendarSummary } from '../domain/summary'
import { fetchCalendarApi } from './fetchCalendarApi'

const month: CalendarSummary = {
  period: { period: 'month', from: '2026-05-01T00:00:00+03:00', to: '2026-06-01T00:00:00+03:00' },
  records: { finished: 2, upcoming: 2 },
  revenue: {
    finished: { amount: 100000, currency: 'UAH' },
    upcoming: { amount: 110000, currency: 'UAH' },
  },
  people: { finished: 2, planned: 3 },
}

describe('fetchCalendarApi.summary', () => {
  it('asks /api/calendar/summary for the chosen period and returns the summary', async () => {
    let asked: URL | undefined
    server.use(
      http.get(apiUrl('/api/calendar/summary'), ({ request }) => {
        asked = new URL(request.url)
        return HttpResponse.json(month)
      }),
    )
    await expect(fetchCalendarApi.summary('month')).resolves.toEqual(month)
    expect(asked?.searchParams.get('period')).toBe('month')
    expect(asked?.searchParams.has('date')).toBe(false)
  })
})
