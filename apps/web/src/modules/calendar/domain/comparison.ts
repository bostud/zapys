import type { Money } from '../../../shared/format/money'

export const COMPARISON_MODES = ['day', 'week', 'month'] as const
export type ComparisonMode = (typeof COMPARISON_MODES)[number]

export type Diff = { abs: number; percent: number | null }
export type MoneyDiff = { abs: Money; percent: number | null }

export type Metrics = {
  records: number
  people: number
  revenue: Money
  averageCheck: Money
  cancelled: number
}

export type ComparedPeriod = { from: string; to: string; metrics: Metrics }

export type ServiceTotals = { records: number; revenue: Money }

export type ServiceRow = {
  id: string
  name: string
  a: ServiceTotals
  b: ServiceTotals
  diff: { records: Diff; revenue: MoneyDiff }
}

export type Comparison = {
  period: ComparisonMode
  /** Whether both periods were cut to the same elapsed part. */
  sameElapsed: boolean
  a: ComparedPeriod
  b: ComparedPeriod
  diff: {
    records: Diff
    people: Diff
    revenue: MoneyDiff
    averageCheck: MoneyDiff
    cancelled: Diff
  }
  services: ServiceRow[]
}

/** 20 → "+20 %", −12.5 → "−12,5 %", null (zero base) → "—". */
export function formatPercent(p: number | null): string {
  if (p === null) return '—'
  const rounded = Math.round(p * 10) / 10
  const sign = rounded > 0 ? '+' : rounded < 0 ? '−' : ''
  return `${sign}${String(Math.abs(rounded)).replace('.', ',')}\u00a0%`
}

/** 2 → "+2", −3 → "−3", 0 → "0". */
export function formatCountDiff(n: number): string {
  return n > 0 ? `+${n}` : n < 0 ? `−${-n}` : '0'
}
