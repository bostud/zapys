// Test fixtures for the services UI: an in-memory /api/services behind MSW.
/* eslint-disable react-refresh/only-export-components */
import { QueryClientProvider } from '@tanstack/react-query'
import { render } from '@testing-library/react'
import { http, HttpResponse } from 'msw'
import type { ReactNode } from 'react'
import { MemoryRouter, Route, Routes, useLocation } from 'react-router'
import { createQueryClient } from '../../../shared/api/queryClient'
import { apiUrl, server } from '../../../test/msw'
import type { ServiceInput, ServiceRow, Usage } from '../domain/service'

type Seed = Partial<Omit<ServiceRow, 'price'>> & { price?: number }

const noUsage: Usage = { count: 0, lastUsedDate: null, mostPopular: false }

/** Installs an in-memory services API and returns its state and request log. */
export function fakeServicesApi(initial: Seed[] = [], currency = 'UAH') {
  const services: ServiceRow[] = initial.map((s, i) => ({
    id: s.id ?? `s${i + 1}`,
    name: s.name ?? `Послуга ${i + 1}`,
    price: { amount: s.price ?? 50000, currency },
    durationMinutes: s.durationMinutes ?? 60,
    active: s.active ?? true,
    createdAt: '2026-03-01T10:00:00Z',
    usage: s.usage ?? noUsage,
  }))
  const requests: { method: string; url: URL; body?: unknown }[] = []
  let seq = services.length

  const key = (name: string) => name.trim().toLowerCase()
  const find = (id: string) => services.find((s) => s.id === id)
  const invalid = (fields: { field: string; code: string }[]) =>
    HttpResponse.json(
      { error: { code: 'validation_failed', message: 'x', fields } },
      { status: 422 },
    )
  const taken = () =>
    HttpResponse.json({ error: { code: 'service_name_taken', message: 'x' } }, { status: 409 })
  const notFound = () => HttpResponse.json({ error: { code: 'not_found' } }, { status: 404 })
  const strip = (s: ServiceRow) => {
    const { usage, ...service } = s
    void usage
    return service
  }

  function check(input: Partial<ServiceInput>, self?: string) {
    if (input.name !== undefined && !input.name.trim())
      return invalid([{ field: 'name', code: 'required' }])
    if (input.durationMinutes !== undefined && input.durationMinutes % 5 !== 0)
      return invalid([{ field: 'durationMinutes', code: 'invalid' }])
    if (
      input.name !== undefined &&
      services.some((s) => s.id !== self && key(s.name) === key(input.name!))
    )
      return taken()
    return null
  }

  function apply(s: ServiceRow, input: Partial<ServiceInput>) {
    if (input.name !== undefined) s.name = input.name.trim()
    if (input.price !== undefined) s.price = { amount: input.price, currency }
    if (input.durationMinutes !== undefined) s.durationMinutes = input.durationMinutes
  }

  server.use(
    http.get(apiUrl('/api/services'), ({ request }) => {
      const url = new URL(request.url)
      requests.push({ method: 'GET', url })
      const all = url.searchParams.get('active') === 'false'
      const items = services
        .filter((s) => all || s.active)
        .sort((a, b) => a.name.localeCompare(b.name, 'uk'))
      const period = url.searchParams.get('period') ?? 'month'
      return HttpResponse.json({
        items,
        period: { period, from: '2026-05-01T00:00:00+03:00', to: '2026-06-01T00:00:00+03:00' },
      })
    }),
    http.post(apiUrl('/api/services'), async ({ request }) => {
      const body = (await request.json()) as ServiceInput
      requests.push({ method: 'POST', url: new URL(request.url), body })
      const bad = check(body)
      if (bad) return bad
      const s: ServiceRow = {
        id: `s${++seq}`,
        name: '',
        price: { amount: 0, currency },
        durationMinutes: 0,
        active: true,
        createdAt: '2026-05-14T10:00:00Z',
        usage: noUsage,
      }
      apply(s, body)
      services.push(s)
      return HttpResponse.json(strip(s), { status: 201 })
    }),
    http.get(apiUrl('/api/services/:id'), ({ params }) => {
      const s = find(String(params.id))
      return s ? HttpResponse.json(strip(s)) : notFound()
    }),
    http.patch(apiUrl('/api/services/:id'), async ({ params, request }) => {
      const s = find(String(params.id))
      if (!s) return notFound()
      const body = (await request.json()) as Partial<ServiceInput>
      requests.push({ method: 'PATCH', url: new URL(request.url), body })
      const bad = check(body, s.id)
      if (bad) return bad
      apply(s, body)
      return HttpResponse.json(strip(s))
    }),
    http.post(apiUrl('/api/services/:id/:action'), ({ params }) => {
      const s = find(String(params.id))
      if (!s) return notFound()
      s.active = params.action === 'activate'
      return HttpResponse.json(strip(s))
    }),
  )
  return { services, requests }
}

function Location() {
  const l = useLocation()
  return <output data-testid="location">{l.pathname + l.search}</output>
}

/** Renders `ui` at `path` with a fresh query client and a location probe. */
export function renderWithRouter(ui: ReactNode, path: string, routePath = '/service/services/*') {
  const client = createQueryClient({ retry: false })
  render(
    <QueryClientProvider client={client}>
      <MemoryRouter initialEntries={[path]}>
        <Routes>
          <Route path={routePath} element={ui} />
          <Route path="*" element={null} />
        </Routes>
        <Location />
      </MemoryRouter>
    </QueryClientProvider>,
  )
  return client
}
