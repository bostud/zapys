import { apiFetch } from '../../../shared/api/client'
import type { SalesApi } from '../application/ports'
import type { Sale, SalesList } from '../domain/sale'

const path = (id: string) => `/api/sales/${encodeURIComponent(id)}`

export const fetchSalesApi: SalesApi = {
  list({ period, date, personId }) {
    const params = new URLSearchParams()
    if (period) params.set('period', period)
    if (date) params.set('date', date)
    if (personId) params.set('personId', personId)
    const qs = params.toString()
    return apiFetch<SalesList>(`/api/sales${qs ? `?${qs}` : ''}`)
  },
  get: (id) => apiFetch<Sale>(path(id)),
  create: (input) => apiFetch<Sale>('/api/sales', { method: 'POST', json: input }),
  cancel: (id) => apiFetch<Sale>(`${path(id)}/cancel`, { method: 'POST' }),
}
