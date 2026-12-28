import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import type { ExpensesQuery } from '../application/ports'
import type { ExpenseInput } from '../domain/expense'
import { fetchExpensesApi as api } from '../infrastructure/fetchExpensesApi'

export const expensesKeys = {
  lists: ['expenses', 'list'] as const,
  list: (q: ExpensesQuery) => ['expenses', 'list', q] as const,
  one: (id: string) => ['expenses', 'one', id] as const,
}

type ListOptions = { enabled?: boolean; staleTime?: number }

export function useExpensesList(q: ExpensesQuery, options: ListOptions = {}) {
  return useQuery({
    queryKey: expensesKeys.list(q),
    queryFn: () => api.list(q),
    placeholderData: keepPreviousData,
    ...options,
  })
}

export function useExpense(id: string) {
  return useQuery({ queryKey: expensesKeys.one(id), queryFn: () => api.get(id) })
}

/** Creates an expense, or changes the one with `id`. */
export function useSaveExpense(id?: string) {
  const client = useQueryClient()
  return useMutation({
    mutationFn: (input: ExpenseInput) => (id ? api.update(id, input) : api.create(input)),
    onSuccess: (expense) => {
      client.setQueryData(expensesKeys.one(expense.id), expense)
      return client.invalidateQueries({ queryKey: expensesKeys.lists })
    },
  })
}

export function useDeleteExpense(id: string) {
  const client = useQueryClient()
  return useMutation({
    mutationFn: () => api.remove(id),
    onSuccess: () => {
      // Its page is still open: ask for it again only when it is opened next.
      void client.invalidateQueries({ queryKey: expensesKeys.one(id), refetchType: 'none' })
      return client.invalidateQueries({ queryKey: expensesKeys.lists })
    },
  })
}
