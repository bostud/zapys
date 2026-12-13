import { apiFetch } from '../../../shared/api/client'
import type { ServicesApi, ServicesPage } from '../application/ports'
import type { Service } from '../domain/service'

const path = (id: string) => `/api/services/${encodeURIComponent(id)}`

export const fetchServicesApi: ServicesApi = {
  list({ all, period, date }) {
    const params = new URLSearchParams()
    if (all) params.set('active', 'false')
    if (period) params.set('period', period)
    if (date) params.set('date', date)
    const qs = params.toString()
    return apiFetch<ServicesPage>(`/api/services${qs ? `?${qs}` : ''}`)
  },
  get: (id) => apiFetch<Service>(path(id)),
  create: (input) => apiFetch<Service>('/api/services', { method: 'POST', json: input }),
  update: (id, input) => apiFetch<Service>(path(id), { method: 'PATCH', json: input }),
  setActive: (id, active) =>
    apiFetch<Service>(`${path(id)}/${active ? 'activate' : 'deactivate'}`, { method: 'POST' }),
}
