import type { Money } from '../../../shared/format/money'

/** Inclusive calendar dates YYYY-MM-DD. */
export type DateRange = { from: string; to: string }

export type BucketUnit = 'day' | 'week' | 'month'

/** A stretch of the range with its income and expenses. */
export type Bucket = DateRange & { income: Money; expense: Money }

export type FinanceSummary = DateRange & {
  unit: BucketUnit
  buckets: Bucket[]
  totals: { income: Money; expense: Money }
}

/** A visit or a sale that brought money. */
export type IncomeOperation = {
  kind: 'visit' | 'sale'
  id: string
  /** RFC 3339 with the organization's offset. */
  at: string
  amount: Money
  personName: string
  /** Visits only. */
  serviceName: string | null
}

export type IncomeList = {
  items: IncomeOperation[]
  total: number
  page: number
  pageSize: number
}
