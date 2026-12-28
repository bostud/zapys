import type { DateRange, FinanceSummary, IncomeList } from '../domain/finance'

export interface FinanceApi {
  summary(range: DateRange): Promise<FinanceSummary>
  /** A page of visits and sales, latest first; pages are counted from 1. */
  income(range: DateRange, page: number): Promise<IncomeList>
}
