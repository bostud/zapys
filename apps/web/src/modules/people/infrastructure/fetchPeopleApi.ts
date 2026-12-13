import { apiFetch } from '../../../shared/api/client'
import type { PeopleApi } from '../application/ports'
import type { Person, PersonCard } from '../domain/person'

export const fetchPeopleApi: PeopleApi = {
  list({ q, archived, cursor }) {
    const params = new URLSearchParams()
    if (q) params.set('q', q)
    if (archived) params.set('archived', 'true')
    if (cursor) params.set('cursor', cursor)
    const qs = params.toString()
    return apiFetch(`/api/people${qs ? `?${qs}` : ''}`)
  },
  get: (id) => apiFetch<PersonCard>(`/api/people/${encodeURIComponent(id)}`),
  create: (input) => apiFetch<Person>('/api/people', { method: 'POST', json: input }),
  update: (id, input) =>
    apiFetch<Person>(`/api/people/${encodeURIComponent(id)}`, { method: 'PATCH', json: input }),
  archive: (id) =>
    apiFetch<Person>(`/api/people/${encodeURIComponent(id)}/archive`, { method: 'POST' }),
  restore: (id) =>
    apiFetch<Person>(`/api/people/${encodeURIComponent(id)}/restore`, { method: 'POST' }),
}
