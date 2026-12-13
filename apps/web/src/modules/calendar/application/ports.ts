import type { Comparison, ComparisonMode } from '../domain/comparison'
import type { CalendarRecord, RecordInput } from '../domain/record'

export type ComparisonQuery = {
  period: ComparisonMode
  /** Any day inside period A / B (YYYY-MM-DD). */
  a: string
  b: string
  sameElapsed: boolean
}

export interface CalendarApi {
  /** Records starting in [from, to) (RFC 3339), at most 42 days. */
  records(from: string, to: string): Promise<CalendarRecord[]>
  create(input: RecordInput): Promise<CalendarRecord>
  update(id: string, input: Partial<RecordInput>): Promise<CalendarRecord>
  cancel(id: string): Promise<CalendarRecord>
  restore(id: string): Promise<CalendarRecord>
  remove(id: string): Promise<void>
  comparison(q: ComparisonQuery): Promise<Comparison>
}
