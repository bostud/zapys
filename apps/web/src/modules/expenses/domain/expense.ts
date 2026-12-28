import type { Money } from '../../../shared/format/money'

export const PURPOSE_MAX_LENGTH = 200

export type Expense = {
  id: string
  /** Calendar date YYYY-MM-DD. */
  spentOn: string
  amount: Money
  /** «На що» витрачено. */
  purpose: string
}

/** What a form sends; the amount is in minor units. */
export type ExpenseInput = { spentOn: string; amount: number; purpose: string }

/** A page of expenses; the totals cover every matching expense, not only the page. */
export type ExpensesList = {
  items: Expense[]
  total: number
  totalAmount: Money
  page: number
  pageSize: number
}
