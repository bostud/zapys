// Reporting periods (reporting-periods spec), mirroring the API's
// platform/period: half-open [from, to) ranges in the organization's time
// zone, weeks from Monday. Both sides pass testdata/periods.json.
import { TZDate } from '@date-fns/tz'
import {
  addDays,
  addMonths,
  addQuarters,
  addWeeks,
  addYears,
  startOfDay,
  startOfMonth,
  startOfQuarter,
  startOfWeek,
  startOfYear,
} from 'date-fns'

export const PERIOD_KINDS = ['day', 'week', 'month', 'quarter', 'year'] as const
export type PeriodKind = (typeof PERIOD_KINDS)[number]

export type Period = {
  kind: PeriodKind
  /** Inclusive start. */
  from: Date
  /** Exclusive end. */
  to: Date
  /** IANA zone the boundaries were computed in. */
  tz: string
}

export function parsePeriodKind(s: string | null | undefined): PeriodKind | null {
  return (PERIOD_KINDS as readonly string[]).includes(s ?? '') ? (s as PeriodKind) : null
}

const starts: Record<PeriodKind, (d: TZDate) => TZDate> = {
  day: (d) => startOfDay(d),
  week: (d) => startOfWeek(d, { weekStartsOn: 1 }),
  month: (d) => startOfMonth(d),
  quarter: (d) => startOfQuarter(d),
  year: (d) => startOfYear(d),
}

const adds: Record<PeriodKind, (d: TZDate, n: number) => TZDate> = {
  day: (d, n) => addDays(d, n),
  week: (d, n) => addWeeks(d, n),
  month: (d, n) => addMonths(d, n),
  quarter: (d, n) => addQuarters(d, n),
  year: (d, n) => addYears(d, n),
}

function make(kind: PeriodKind, start: TZDate, tz: string): Period {
  return { kind, from: new Date(start.getTime()), to: new Date(adds[kind](start, 1).getTime()), tz }
}

/** The period of the given kind containing instant `at`, as seen in `tz`. */
export function containing(kind: PeriodKind, at: Date, tz: string): Period {
  return make(kind, starts[kind](new TZDate(at.getTime(), tz)), tz)
}

const DATE_RE = /^(\d{4})-(\d{2})-(\d{2})$/

/** The period containing calendar date `date` (YYYY-MM-DD) in `tz`. */
export function ofDate(kind: PeriodKind, date: string, tz: string): Period {
  const m = DATE_RE.exec(date)
  if (!m) throw new RangeError(`not a YYYY-MM-DD date: ${date}`)
  const [y, mo, d] = [Number(m[1]), Number(m[2]) - 1, Number(m[3])]
  // Noon: inside the local day whatever DST does around midnight.
  const noon = new TZDate(y, mo, d, 12, 0, 0, tz)
  if (noon.getFullYear() !== y || noon.getMonth() !== mo || noon.getDate() !== d) {
    throw new RangeError(`no such date: ${date}`)
  }
  return make(kind, starts[kind](noon), tz)
}

export function previous(p: Period): Period {
  return make(p.kind, adds[p.kind](new TZDate(p.from.getTime(), p.tz), -1), p.tz)
}

export function next(p: Period): Period {
  return make(p.kind, new TZDate(p.to.getTime(), p.tz), p.tz)
}

const pad = (n: number) => String(n).padStart(2, '0')

/** The period's first day as YYYY-MM-DD (the API's `date` parameter). */
export function dateParam(p: Period): string {
  const d = new TZDate(p.from.getTime(), p.tz)
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`
}

export const MONTHS = [
  'січень',
  'лютий',
  'березень',
  'квітень',
  'травень',
  'червень',
  'липень',
  'серпень',
  'вересень',
  'жовтень',
  'листопад',
  'грудень',
]
export const MONTHS_GENITIVE = [
  'січня',
  'лютого',
  'березня',
  'квітня',
  'травня',
  'червня',
  'липня',
  'серпня',
  'вересня',
  'жовтня',
  'листопада',
  'грудня',
]
const QUARTERS = ['I', 'II', 'III', 'IV']

/** Human label: «29 березня 2026», «23–29 березня 2026», «II квартал 2026»… */
export function periodLabel(p: Period): string {
  const start = new TZDate(p.from.getTime(), p.tz)
  const y = start.getFullYear()
  const m = start.getMonth()
  switch (p.kind) {
    case 'day':
      return `${start.getDate()} ${MONTHS_GENITIVE[m]} ${y}`
    case 'week': {
      const last = addDays(new TZDate(p.to.getTime(), p.tz), -1)
      const [ly, lm, ld] = [last.getFullYear(), last.getMonth(), last.getDate()]
      if (ly !== y) {
        return `${start.getDate()} ${MONTHS_GENITIVE[m]} ${y} – ${ld} ${MONTHS_GENITIVE[lm]} ${ly}`
      }
      if (lm !== m)
        return `${start.getDate()} ${MONTHS_GENITIVE[m]} – ${ld} ${MONTHS_GENITIVE[lm]} ${y}`
      return `${start.getDate()}–${ld} ${MONTHS_GENITIVE[m]} ${y}`
    }
    case 'month':
      return `${MONTHS[m]} ${y}`
    case 'quarter':
      return `${QUARTERS[Math.floor(m / 3)]} квартал ${y}`
    case 'year':
      return String(y)
  }
}
