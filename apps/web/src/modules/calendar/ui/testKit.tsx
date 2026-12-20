// Test fixtures for the calendar UI: an in-memory /api/calendar behind MSW.
import { http, HttpResponse } from 'msw'
import { apiUrl, server } from '../../../test/msw'
import type { Comparison } from '../domain/comparison'
import type { CalendarRecord, RecordInput } from '../domain/record'
import type { CalendarSummary, SummaryPeriod } from '../domain/summary'

type Seed = Partial<CalendarRecord> & Pick<CalendarRecord, 'startsAt'>

const names: Record<string, string> = {
  p1: 'Олена Коваль',
  p2: 'Ірина Бойко',
  s1: 'Манікюр',
  s2: 'Педикюр',
}
const defaults: Record<string, { price: number; durationMinutes: number }> = {
  s1: { price: 60000, durationMinutes: 90 },
  s2: { price: 70000, durationMinutes: 60 },
}

function endOf(startsAt: string, minutes: number) {
  const end = new Date(new Date(startsAt).getTime() + minutes * 60000)
  // Keep the start's offset, like the API (fine for tests without a DST change inside).
  const offset = startsAt.slice(19) || 'Z'
  const shifted = new Date(end.getTime() + offsetMinutes(offset) * 60000)
  return shifted.toISOString().slice(0, 19) + offset
}

function offsetMinutes(offset: string) {
  if (offset === 'Z') return 0
  const sign = offset.startsWith('-') ? -1 : 1
  const [h, m] = offset.slice(1).split(':').map(Number)
  return sign * (h! * 60 + m!)
}

/** Canned summaries by period; a period without one answers 404. */
export type Summaries = Partial<Record<SummaryPeriod, CalendarSummary>>

/** A summary with zeros, overridden by `over`. */
export function summaryOf(
  period: CalendarSummary['period'],
  over: Partial<Omit<CalendarSummary, 'period'>> = {},
): CalendarSummary {
  const uah = (amount: number) => ({ amount, currency: 'UAH' })
  return {
    period,
    records: { finished: 0, upcoming: 0 },
    revenue: { finished: uah(0), upcoming: uah(0) },
    people: { finished: 0, planned: 0 },
    ...over,
  }
}

/** Installs an in-memory calendar API and returns its state and request log. */
export function fakeCalendarApi(
  initial: Seed[] = [],
  comparison?: Comparison,
  summaries: Summaries = {},
) {
  const records: CalendarRecord[] = initial.map((r, i) => {
    const durationMinutes = r.durationMinutes ?? 60
    return {
      id: r.id ?? `r${i + 1}`,
      personId: r.personId ?? 'p1',
      personName: r.personName ?? names[r.personId ?? 'p1']!,
      serviceId: r.serviceId ?? 's1',
      serviceName: r.serviceName ?? names[r.serviceId ?? 's1']!,
      startsAt: r.startsAt,
      endsAt: r.endsAt ?? endOf(r.startsAt, durationMinutes),
      durationMinutes,
      price: r.price ?? { amount: 60000, currency: 'UAH' },
      note: r.note ?? '',
      status: r.status ?? 'scheduled',
    }
  })
  const requests: { method: string; url: URL; body?: unknown }[] = []
  let seq = records.length
  let failNextUpdate: { field: string; code: string } | null = null

  const find = (id: string) => records.find((r) => r.id === id)
  const notFound = () => HttpResponse.json({ error: { code: 'not_found' } }, { status: 404 })
  const invalid = (field: string, code: string) =>
    HttpResponse.json(
      { error: { code: 'validation_failed', message: 'x', fields: [{ field, code }] } },
      { status: 422 },
    )

  function apply(r: CalendarRecord, input: Partial<RecordInput>) {
    if (input.personId !== undefined) {
      r.personId = input.personId
      r.personName = names[input.personId] ?? input.personId
    }
    if (input.serviceId !== undefined) {
      r.serviceId = input.serviceId
      r.serviceName = names[input.serviceId] ?? input.serviceId
    }
    if (input.startsAt !== undefined) r.startsAt = input.startsAt
    if (input.durationMinutes !== undefined) r.durationMinutes = input.durationMinutes
    if (input.price !== undefined) r.price = { amount: input.price, currency: 'UAH' }
    if (input.note !== undefined) r.note = input.note
    r.endsAt = endOf(r.startsAt, r.durationMinutes)
  }

  server.use(
    http.get(apiUrl('/api/calendar/records'), ({ request }) => {
      const url = new URL(request.url)
      requests.push({ method: 'GET', url })
      const from = new Date(url.searchParams.get('from')!).getTime()
      const to = new Date(url.searchParams.get('to')!).getTime()
      const items = records
        .filter((r) => {
          const t = new Date(r.startsAt).getTime()
          return t >= from && t < to
        })
        .sort((x, y) => new Date(x.startsAt).getTime() - new Date(y.startsAt).getTime())
      return HttpResponse.json({ items })
    }),
    http.post(apiUrl('/api/calendar/records'), async ({ request }) => {
      const body = (await request.json()) as RecordInput
      requests.push({ method: 'POST', url: new URL(request.url), body })
      if (!body.personId) return invalid('personId', 'required')
      if (!body.serviceId) return invalid('serviceId', 'required')
      const d = defaults[body.serviceId] ?? { price: 0, durationMinutes: 60 }
      const r: CalendarRecord = {
        id: `r${++seq}`,
        personId: '',
        personName: '',
        serviceId: '',
        serviceName: '',
        startsAt: body.startsAt,
        endsAt: '',
        durationMinutes: d.durationMinutes,
        price: { amount: d.price, currency: 'UAH' },
        note: '',
        status: 'scheduled',
      }
      apply(r, body)
      records.push(r)
      return HttpResponse.json(r, { status: 201 })
    }),
    http.patch(apiUrl('/api/calendar/records/:id'), async ({ params, request }) => {
      const r = find(String(params.id))
      if (!r) return notFound()
      const body = (await request.json()) as Partial<RecordInput>
      requests.push({ method: 'PATCH', url: new URL(request.url), body })
      if (failNextUpdate) {
        const { field, code } = failNextUpdate
        failNextUpdate = null
        return invalid(field, code)
      }
      apply(r, body)
      return HttpResponse.json(r)
    }),
    http.post(apiUrl('/api/calendar/records/:id/:action'), ({ params, request }) => {
      const r = find(String(params.id))
      if (!r) return notFound()
      requests.push({ method: 'POST', url: new URL(request.url) })
      r.status = params.action === 'cancel' ? 'cancelled' : 'scheduled'
      return HttpResponse.json(r)
    }),
    http.delete(apiUrl('/api/calendar/records/:id'), ({ params, request }) => {
      const i = records.findIndex((r) => r.id === params.id)
      if (i < 0) return notFound()
      requests.push({ method: 'DELETE', url: new URL(request.url) })
      records.splice(i, 1)
      return new HttpResponse(null, { status: 204 })
    }),
    http.get(apiUrl('/api/calendar/comparison'), ({ request }) => {
      requests.push({ method: 'GET', url: new URL(request.url) })
      return comparison ? HttpResponse.json(comparison) : notFound()
    }),
    http.get(apiUrl('/api/calendar/summary'), ({ request }) => {
      const url = new URL(request.url)
      requests.push({ method: 'GET', url })
      const s = summaries[(url.searchParams.get('period') ?? 'week') as SummaryPeriod]
      return s ? HttpResponse.json(s) : notFound()
    }),
  )
  return {
    records,
    requests,
    /** The next PATCH answers 422 with this field error. */
    failNextUpdate: (field: string, code: string) => {
      failNextUpdate = { field, code }
    },
  }
}
