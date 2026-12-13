import { describe, expect, it } from 'vitest'
import { formatCountDiff, formatPercent } from '../domain/comparison'
import { todayIn, zonedInstant, zonedParts } from './time'

describe('zonedParts', () => {
  it('reads date and clock in the organization zone', () => {
    expect(zonedParts('2026-05-14T07:00:00Z', 'Europe/Kyiv')).toEqual({
      date: '2026-05-14',
      time: '10:00',
    })
    expect(zonedParts('2026-05-13T22:30:00Z', 'Europe/Kyiv')).toEqual({
      date: '2026-05-14',
      time: '01:30',
    })
  })
})

describe('zonedInstant', () => {
  it('writes RFC 3339 with the offset of that date', () => {
    expect(zonedInstant('2026-05-14', '10:00', 'Europe/Kyiv')).toBe('2026-05-14T10:00:00+03:00')
    expect(zonedInstant('2026-01-14', '10:00', 'Europe/Kyiv')).toBe('2026-01-14T10:00:00+02:00')
    expect(zonedInstant('2026-03-29', '04:00', 'Europe/Kyiv')).toBe('2026-03-29T04:00:00+03:00')
  })

  it('round-trips with zonedParts', () => {
    const iso = zonedInstant('2026-10-25', '14:30', 'Europe/Warsaw')
    expect(zonedParts(iso, 'Europe/Warsaw')).toEqual({ date: '2026-10-25', time: '14:30' })
  })
})

describe('todayIn', () => {
  it('is the date in the zone, not on the device', () => {
    expect(todayIn('Europe/Kyiv', new Date('2026-05-13T22:30:00Z'))).toBe('2026-05-14')
  })
})

describe('formatPercent', () => {
  it.each([
    [20, '+20 %'],
    [-12.54, '−12,5 %'],
    [0, '0 %'],
    [null, '—'],
  ])('%s → %s', (p, text) => {
    expect(formatPercent(p).replace(/\s/g, ' ')).toBe(text)
  })

  it('counts with a sign', () => {
    expect([formatCountDiff(2), formatCountDiff(-3), formatCountDiff(0)]).toEqual(['+2', '−3', '0'])
  })
})
