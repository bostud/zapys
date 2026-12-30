import { apiFetch } from '../../../shared/api/client'
import type { FinanceApi } from '../application/ports'
import type { FinanceSummary, IncomeList } from '../domain/finance'

export const fetchFinanceApi: FinanceApi = {
  summary: ({ from, to }) =>
    apiFetch<FinanceSummary>(`/api/finance/summary?${new URLSearchParams({ from, to })}`),
  income: ({ from, to }, page) =>
    apiFetch<IncomeList>(
      `/api/finance/income?${new URLSearchParams({ from, to, page: String(page) })}`,
    ),
}
