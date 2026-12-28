import type { Expense, ExpenseInput, ExpensesList } from '../domain/expense'

export type ExpensesQuery = {
  /** Inclusive dates YYYY-MM-DD. */
  from?: string
  to?: string
  /** Inclusive amounts in minor units. */
  minAmount?: number
  maxAmount?: number
  /** Text to find in the purpose. */
  q?: string
  /** From 1. */
  page: number
}

export interface ExpensesApi {
  list(query: ExpensesQuery): Promise<ExpensesList>
  get(id: string): Promise<Expense>
  create(input: ExpenseInput): Promise<Expense>
  update(id: string, input: ExpenseInput): Promise<Expense>
  remove(id: string): Promise<void>
}
