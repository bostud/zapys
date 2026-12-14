// Test fixtures for the people UI: an in-memory /api/people behind MSW.
/* eslint-disable react-refresh/only-export-components */
import { QueryClientProvider } from '@tanstack/react-query'
import { render } from '@testing-library/react'
import { http, HttpResponse } from 'msw'
import type { ReactNode } from 'react'
import { MemoryRouter, Route, Routes, useLocation } from 'react-router'
import { createQueryClient } from '../../../shared/api/queryClient'
import { apiUrl, server } from '../../../test/msw'
import type { Activity, Person, PersonInput } from '../domain/person'

type Stored = Person & { activity?: Activity }

const noActivity: Activity = {
  lastService: null,
  lastVisitDate: null,
  lastSale: null,
  totalServices: 0,
  totalSales: 0,
  totalVisits: 0,
}

function platformOf(url: string): Person['socialLinks'][number]['platform'] {
  if (url.includes('instagram.com')) return 'instagram'
  if (url.includes('t.me')) return 'telegram'
  if (url.includes('facebook.com')) return 'facebook'
  return 'other'
}

/** Installs an in-memory people API and returns its state and request log. */
export function fakePeopleApi(initial: Partial<Stored>[] = []) {
  const people: Stored[] = initial.map((p, i) => ({
    id: p.id ?? `p${i + 1}`,
    fullName: p.fullName ?? `Людина ${i + 1}`,
    phone: p.phone ?? null,
    archived: p.archived ?? false,
    socialLinks: p.socialLinks ?? [],
    referredById: p.referredById ?? null,
    createdAt: '2026-03-01T10:00:00Z',
    activity: p.activity,
  }))
  const requests: { method: string; url: URL; body?: unknown }[] = []
  let seq = people.length

  const find = (id: string) => people.find((p) => p.id === id)
  const ref = (p: Stored) => ({ id: p.id, fullName: p.fullName, archived: p.archived })
  const invalid = (fields: { field: string; code: string }[]) =>
    HttpResponse.json(
      { error: { code: 'validation_failed', message: 'x', fields } },
      { status: 422 },
    )
  const notFound = () => HttpResponse.json({ error: { code: 'not_found' } }, { status: 404 })

  function apply(target: Stored, input: Partial<PersonInput>) {
    if (input.fullName !== undefined) target.fullName = input.fullName.trim()
    if (input.phone !== undefined)
      target.phone = input.phone ? input.phone.replace(/[^+\d]/g, '') : null
    if (input.socialLinks !== undefined)
      target.socialLinks = input.socialLinks.map((url) => ({ url, platform: platformOf(url) }))
    if (input.referredById !== undefined) target.referredById = input.referredById
  }

  function validate(input: Partial<PersonInput>) {
    if (input.fullName !== undefined && !input.fullName.trim())
      return invalid([{ field: 'fullName', code: 'required' }])
    if (input.phone && input.phone.replace(/\D/g, '').length < 9)
      return invalid([{ field: 'phone', code: 'invalid' }])
    return null
  }

  server.use(
    http.get(apiUrl('/api/people'), ({ request }) => {
      const url = new URL(request.url)
      requests.push({ method: 'GET', url })
      const q = (url.searchParams.get('q') ?? '').toLowerCase()
      const digits = q.replace(/\D/g, '')
      const archived = url.searchParams.get('archived') === 'true'
      const all = people
        .filter((p) => p.archived === archived)
        .filter(
          (p) =>
            !q ||
            p.fullName.toLowerCase().includes(q) ||
            (digits.length >= 3 && (p.phone ?? '').includes(digits)),
        )
        .sort((a, b) => a.fullName.localeCompare(b.fullName, 'uk'))
      const start = Number(url.searchParams.get('cursor') ?? 0)
      const items = all
        .slice(start, start + 50)
        .map(ref)
        .map((r) => ({
          ...r,
          phone: find(r.id)!.phone,
          lastVisitDate: find(r.id)!.activity?.lastVisitDate ?? null,
        }))
      const next = start + 50 < all.length ? String(start + 50) : null
      return HttpResponse.json({ items, nextCursor: next })
    }),
    http.post(apiUrl('/api/people'), async ({ request }) => {
      const body = (await request.json()) as PersonInput
      requests.push({ method: 'POST', url: new URL(request.url), body })
      const bad = validate(body)
      if (bad) return bad
      const p: Stored = {
        id: `p${++seq}`,
        fullName: '',
        phone: null,
        archived: false,
        socialLinks: [],
        referredById: null,
        createdAt: '2026-03-26T10:00:00Z',
      }
      apply(p, body)
      people.push(p)
      return HttpResponse.json(p, { status: 201 })
    }),
    http.get(apiUrl('/api/people/:id'), ({ params }) => {
      const p = find(String(params.id))
      if (!p) return notFound()
      const referredBy = p.referredById ? find(p.referredById) : undefined
      return HttpResponse.json({
        ...p,
        activity: p.activity ?? noActivity,
        referredBy: referredBy ? ref(referredBy) : null,
        referrals: people.filter((x) => x.referredById === p.id).map(ref),
      })
    }),
    http.patch(apiUrl('/api/people/:id'), async ({ params, request }) => {
      const p = find(String(params.id))
      if (!p) return notFound()
      const body = (await request.json()) as Partial<PersonInput>
      requests.push({ method: 'PATCH', url: new URL(request.url), body })
      const bad = validate(body)
      if (bad) return bad
      apply(p, body)
      return HttpResponse.json(p)
    }),
    http.post(apiUrl('/api/people/:id/:action'), ({ params }) => {
      const p = find(String(params.id))
      if (!p) return notFound()
      p.archived = params.action === 'archive'
      return HttpResponse.json(p)
    }),
  )
  return { people, requests }
}

function Location() {
  const l = useLocation()
  return <output data-testid="location">{l.pathname + l.search}</output>
}

/** Renders `ui` at `path` with a fresh query client and a location probe. */
export function renderWithRouter(ui: ReactNode, path: string, routePath = '/service/people/*') {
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
