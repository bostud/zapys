import { describe, expect, it } from 'vitest'
import { containing } from '../../../shared/period/period'
import { matchPeriod, rangeErrors, rangeOf } from './range'

const tz = 'Europe/Kyiv'
const now = new Date('2026-05-14T09:00:00Z')

describe('rangeOf', () => {
  it('includes both ends of a period', () => {
    expect(rangeOf(containing('month', now, tz))).toEqual({ from: '2026-05-01', to: '2026-05-31' })
    expect(rangeOf(containing('week', now, tz))).toEqual({ from: '2026-05-11', to: '2026-05-17' })
    expect(rangeOf(containing('day', now, tz))).toEqual({ from: '2026-05-14', to: '2026-05-14' })
    // The clocks go forward on this day.
    const march = new Date('2026-03-29T09:00:00Z')
    expect(rangeOf(containing('week', march, tz))).toEqual({
      from: '2026-03-23',
      to: '2026-03-29',
    })
  })
})

describe('matchPeriod', () => {
  it.each([
    ['2026-05-14', '2026-05-14', 'day'],
    ['2026-05-11', '2026-05-17', 'week'],
    ['2026-02-01', '2026-02-28', 'month'],
    ['2026-05-01', '2026-05-20', undefined],
    ['2026-05-12', '2026-05-18', undefined],
    ['2026-01-01', '2026-12-31', undefined],
  ])('%s – %s is %s', (from, to, kind) => {
    expect(matchPeriod({ from, to }, tz)?.kind).toBe(kind)
  })
})

describe('rangeErrors', () => {
  it.each([
    ['2026-05-01', '2026-05-01', {}],
    ['2024-01-01', '2028-12-31', {}],
    ['2024-01-01', '2029-01-01', { to: 'Проміжок не може бути довшим за 5 років' }],
    ['2026-05-02', '2026-05-01', { from: 'Дата «від» пізніша за «до»' }],
    ['', '2026-05-01', { from: 'Вкажіть дату' }],
    ['2026-05-01', '', { to: 'Вкажіть дату' }],
  ])('%s – %s', (from, to, want) => {
    expect(rangeErrors({ from, to })).toEqual(want)
  })
})
