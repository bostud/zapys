import { apiFetch } from '../../../shared/api/client'
import type { CalendarApi } from '../application/ports'
import type { Comparison } from '../domain/comparison'
import type { CalendarRecord } from '../domain/record'
import type { CalendarSummary } from '../domain/summary'

const record = (id: string) => `/api/calendar/records/${encodeURIComponent(id)}`

export const fetchCalendarApi: CalendarApi = {
  async records(from, to) {
    const qs = new URLSearchParams({ from, to })
    const body = await apiFetch<{ items: CalendarRecord[] }>(`/api/calendar/records?${qs}`)
    return body.items
  },
  create: (input) =>
    apiFetch<CalendarRecord>('/api/calendar/records', { method: 'POST', json: input }),
  update: (id, input) => apiFetch<CalendarRecord>(record(id), { method: 'PATCH', json: input }),
  cancel: (id) => apiFetch<CalendarRecord>(`${record(id)}/cancel`, { method: 'POST' }),
  restore: (id) => apiFetch<CalendarRecord>(`${record(id)}/restore`, { method: 'POST' }),
  remove: (id) => apiFetch<void>(record(id), { method: 'DELETE' }),
  comparison({ period, a, b, sameElapsed }) {
    const qs = new URLSearchParams({ period, a, b, sameElapsed: String(sameElapsed) })
    return apiFetch<Comparison>(`/api/calendar/comparison?${qs}`)
  },
  summary: (period) =>
    apiFetch<CalendarSummary>(`/api/calendar/summary?${new URLSearchParams({ period })}`),
}
