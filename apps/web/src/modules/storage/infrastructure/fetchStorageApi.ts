import { apiFetch } from '../../../shared/api/client'
import type { StorageApi, StoragePage } from '../application/ports'
import type { Item, Movement } from '../domain/item'

const path = (id: string) => `/api/storage/items/${encodeURIComponent(id)}`

export const fetchStorageApi: StorageApi = {
  list({ q, filter, period, date }) {
    const params = new URLSearchParams()
    if (q) params.set('q', q)
    if (filter && filter !== 'all') params.set('filter', filter)
    if (period) params.set('period', period)
    if (date) params.set('date', date)
    const qs = params.toString()
    return apiFetch<StoragePage>(`/api/storage/items${qs ? `?${qs}` : ''}`)
  },
  get: (id) => apiFetch<Item>(path(id)),
  create: (input) => apiFetch<Item>('/api/storage/items', { method: 'POST', json: input }),
  update: (id, input) => apiFetch<Item>(path(id), { method: 'PATCH', json: input }),
  receive: (id, input) => apiFetch<Item>(`${path(id)}/receipts`, { method: 'POST', json: input }),
  writeOff: (id, input) =>
    apiFetch<Item>(`${path(id)}/write-offs`, { method: 'POST', json: input }),
  setArchived: (id, archived) =>
    apiFetch<Item>(`${path(id)}/${archived ? 'archive' : 'restore'}`, { method: 'POST' }),
  async movements(id) {
    const body = await apiFetch<{ items: Movement[] }>(`${path(id)}/movements`)
    return body.items
  },
}
