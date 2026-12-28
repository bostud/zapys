import { apiFetch } from '../../../shared/api/client'
import type { ExpensesApi } from '../application/ports'
import type { Expense, ExpensesList } from '../domain/expense'

const path = (id: string) => `/api/expenses/${encodeURIComponent(id)}`

export const fetchExpensesApi: ExpensesApi = {
  list(query) {
    const params = new URLSearchParams()
    for (const [key, value] of Object.entries(query))
      if (value !== undefined) params.set(key, String(value))
    return apiFetch<ExpensesList>(`/api/expenses?${params}`)
  },
  get: (id) => apiFetch<Expense>(path(id)),
  create: (input) => apiFetch<Expense>('/api/expenses', { method: 'POST', json: input }),
  update: (id, input) => apiFetch<Expense>(path(id), { method: 'PATCH', json: input }),
  remove: (id) => apiFetch<void>(path(id), { method: 'DELETE' }),
}
