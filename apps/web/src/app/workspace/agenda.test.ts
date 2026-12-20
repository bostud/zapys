import { describe, expect, it } from 'vitest'
import type { CalendarRecord } from '../../modules/calendar/domain/record'
import { durationUntil, nowIndex, rowState, todayRange } from './agenda'

const at = (startsAt: string, endsAt: string, status: CalendarRecord['status'] = 'scheduled') =>
  ({ startsAt, endsAt, status }) as CalendarRecord

const r10 = at('2026-05-14T10:00:00+03:00', '2026-05-14T11:00:00+03:00')
const now = (hhmm: string) => new Date(`2026-05-14T${hhmm}:00+03:00`)

describe('rowState', () => {
  it('a record not started yet is upcoming', () => {
    expect(rowState(r10, now('09:59'))).toBe('upcoming')
  })

  it('a record in progress is ongoing, from its very start', () => {
    expect(rowState(r10, now('10:00'))).toBe('ongoing')
    expect(rowState(r10, now('10:59'))).toBe('ongoing')
  })

  it('a record that has just ended is past', () => {
    expect(rowState(r10, now('11:00'))).toBe('past')
  })

  it('a cancelled record is cancelled whatever the time', () => {
    const c = { ...r10, status: 'cancelled' } as CalendarRecord
    expect(rowState(c, now('09:00'))).toBe('cancelled')
    expect(rowState(c, now('12:00'))).toBe('cancelled')
  })
})

describe('nowIndex', () => {
  const day = [
    at('2026-05-14T09:00:00+03:00', '2026-05-14T10:00:00+03:00'),
    at('2026-05-14T12:00:00+03:00', '2026-05-14T13:00:00+03:00'),
    at('2026-05-14T16:00:00+03:00', '2026-05-14T17:00:00+03:00'),
  ]

  it('stands before the first record that starts after now', () => {
    expect(nowIndex(day, now('12:30'))).toBe(2)
    expect(nowIndex(day, now('08:00'))).toBe(0)
  })

  it('a record starting right now is above the marker', () => {
    expect(nowIndex(day, now('16:00'))).toBe(3)
  })

  it('stands at the end when every record has started', () => {
    expect(nowIndex(day, now('20:00'))).toBe(3)
  })

  it('is 0 for an empty day', () => {
    expect(nowIndex([], now('12:00'))).toBe(0)
  })
})

describe('todayRange', () => {
  it('is today 00:00 to tomorrow 00:00 in the zone', () => {
    expect(todayRange('2026-05-14', 'Europe/Kyiv')).toEqual({
      from: '2026-05-14T00:00:00+03:00',
      to: '2026-05-15T00:00:00+03:00',
    })
  })

  it('carries each end’s own offset across a daylight saving change', () => {
    expect(todayRange('2026-03-29', 'Europe/Kyiv')).toEqual({
      from: '2026-03-29T00:00:00+02:00',
      to: '2026-03-30T00:00:00+03:00',
    })
  })

  it('rolls over the end of a month and a year', () => {
    expect(todayRange('2026-12-31', 'Europe/Kyiv').to).toBe('2027-01-01T00:00:00+02:00')
  })
})

describe('durationUntil', () => {
  const r12 = at('2026-05-14T12:00:00+03:00', '2026-05-14T13:00:00+03:00')

  it('rounds the time since the start down to 5 minutes', () => {
    expect(durationUntil(r12, now('12:42'))).toBe(40)
    expect(durationUntil(r12, now('12:45'))).toBe(45)
  })

  it('is never shorter than 5 minutes', () => {
    expect(durationUntil(r12, now('12:02'))).toBe(5)
    expect(durationUntil(r12, now('12:05'))).toBe(5)
  })
})
