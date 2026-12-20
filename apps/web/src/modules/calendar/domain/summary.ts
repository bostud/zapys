import type { Money } from '../../../shared/format/money'

/** Periods the home page summary offers (home-dashboard spec). */
export const SUMMARY_PERIODS = ['day', 'week', 'month'] as const
export type SummaryPeriod = (typeof SUMMARY_PERIODS)[number]

/**
 * A period's calendar summary (calendar-summary spec): cancelled records are
 * left out; a record is finished once its end has passed.
 */
export type CalendarSummary = {
  /** Boundaries, RFC 3339 with the organization's offset. */
  period: { period: SummaryPeriod; from: string; to: string }
  records: { finished: number; upcoming: number }
  revenue: { finished: Money; upcoming: Money }
  /** People with a finished record, out of everyone booked in the period. */
  people: { finished: number; planned: number }
}
