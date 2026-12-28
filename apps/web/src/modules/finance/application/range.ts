import { dateParam, ofDate, type Period, type PeriodKind } from '../../../shared/period/period'
import type { DateRange } from '../domain/finance'

export const RANGE_KINDS = ['day', 'week', 'month'] as const satisfies readonly PeriodKind[]

const DAY = 24 * 60 * 60 * 1000
/** Five years, as the API allows. */
const MAX_DAYS = 1827

/** A period's first and last day; the period itself ends before its `to`. */
export function rangeOf(period: Period): DateRange {
  const last = { ...period, from: new Date(period.to.getTime() - 1) }
  return { from: dateParam(period), to: dateParam(last) }
}

/** The whole day, week or month the range is, if it is one. */
export function matchPeriod(range: DateRange, tz: string): Period | undefined {
  return RANGE_KINDS.map((kind) => ofDate(kind, range.from, tz)).find((period) => {
    const { from, to } = rangeOf(period)
    return from === range.from && to === range.to
  })
}

/** Field → message for a range that cannot be shown. */
export function rangeErrors({ from, to }: DateRange): { from?: string; to?: string } {
  if (!from) return { from: 'Вкажіть дату' }
  if (!to) return { to: 'Вкажіть дату' }
  if (from > to) return { from: 'Дата «від» пізніша за «до»' }
  if ((Date.parse(to) - Date.parse(from)) / DAY + 1 > MAX_DAYS)
    return { to: 'Проміжок не може бути довшим за 5 років' }
  return {}
}

export function isValidRange(range: DateRange): boolean {
  return Object.keys(rangeErrors(range)).length === 0
}
