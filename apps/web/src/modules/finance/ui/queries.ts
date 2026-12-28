import { keepPreviousData, useQuery } from '@tanstack/react-query'
import type { DateRange } from '../domain/finance'
import { fetchFinanceApi as api } from '../infrastructure/fetchFinanceApi'

// Visits, sales and expenses change in their own sections, which know nothing
// about this one: always ask again when it is opened.
export const ALWAYS_FRESH = { staleTime: 0 }

export function useFinanceSummary({ from, to }: DateRange, enabled: boolean) {
  return useQuery({
    queryKey: ['finance', 'summary', from, to],
    queryFn: () => api.summary({ from, to }),
    placeholderData: keepPreviousData,
    enabled,
    ...ALWAYS_FRESH,
  })
}

export function useIncome({ from, to }: DateRange, page: number, enabled: boolean) {
  return useQuery({
    queryKey: ['finance', 'income', from, to, page],
    queryFn: () => api.income({ from, to }, page),
    placeholderData: keepPreviousData,
    enabled,
    ...ALWAYS_FRESH,
  })
}
