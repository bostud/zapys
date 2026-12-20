import { zonedInstant } from '../../modules/calendar/application/time'
import type { CalendarRecord } from '../../modules/calendar/domain/record'

/** How a record of today looks in the «Сьогодні» block (home-dashboard spec). */
export type RowState = 'cancelled' | 'past' | 'ongoing' | 'upcoming'

const ms = (at: string) => new Date(at).getTime()

/** Past once its end has passed (the summary's «завершено»); ongoing from its start. */
export function rowState(r: CalendarRecord, now: Date): RowState {
  if (r.status === 'cancelled') return 'cancelled'
  const t = now.getTime()
  if (ms(r.endsAt) <= t) return 'past'
  if (ms(r.startsAt) <= t) return 'ongoing'
  return 'upcoming'
}

/** Where the «Зараз» marker stands: before the first record that starts after now. */
export function nowIndex(sorted: CalendarRecord[], now: Date): number {
  const i = sorted.findIndex((r) => ms(r.startsAt) > now.getTime())
  return i < 0 ? sorted.length : i
}

/** Today 00:00 to tomorrow 00:00 in `tz`; the records query key of the home page. */
export function todayRange(today: string, tz: string): { from: string; to: string } {
  return { from: zonedInstant(today, '00:00', tz), to: zonedInstant(nextDay(today), '00:00', tz) }
}

export function nextDay(date: string): string {
  const [y, m, d] = date.split('-').map(Number)
  return new Date(Date.UTC(y!, m! - 1, d! + 1)).toISOString().slice(0, 10)
}

/**
 * The duration that ends a record in progress at `now`: rounded down to
 * 5 minutes, at least 5 (the calendar's duration rule).
 */
export function durationUntil(r: CalendarRecord, now: Date): number {
  const minutes = Math.floor((now.getTime() - ms(r.startsAt)) / 60_000)
  return Math.max(5, Math.floor(minutes / 5) * 5)
}
