import { TZDate } from '@date-fns/tz'

const pad = (n: number) => String(n).padStart(2, '0')

/** An instant's calendar date and wall clock in `tz`: {date: "2026-05-14", time: "10:00"}. */
export function zonedParts(at: string | Date, tz: string): { date: string; time: string } {
  const d = new TZDate(new Date(at).getTime(), tz)
  return {
    date: `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`,
    time: `${pad(d.getHours())}:${pad(d.getMinutes())}`,
  }
}

/** Date and wall clock in `tz` → RFC 3339 with the zone's offset. */
export function zonedInstant(date: string, time: string, tz: string): string {
  const [y, mo, d] = date.split('-').map(Number)
  const [h, mi] = time.split(':').map(Number)
  const t = new TZDate(y!, mo! - 1, d!, h!, mi!, 0, tz)
  const offset = -t.getTimezoneOffset()
  const sign = offset >= 0 ? '+' : '-'
  const abs = Math.abs(offset)
  return `${date}T${pad(t.getHours())}:${pad(t.getMinutes())}:00${sign}${pad(Math.floor(abs / 60))}:${pad(abs % 60)}`
}

/** Today's date in `tz`. */
export function todayIn(tz: string, now = new Date()): string {
  return zonedParts(now, tz).date
}

/** Where a click on an empty place starts a record: its time, or 09:00 on a month day. */
export function slotStart(
  click: { dateStr: string; allDay: boolean },
  tz: string,
): { date: string; time: string } {
  if (click.allDay) return { date: click.dateStr.slice(0, 10), time: '09:00' }
  return zonedParts(click.dateStr, tz)
}
