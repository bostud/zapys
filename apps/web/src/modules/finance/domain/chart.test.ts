import { describe, expect, it } from 'vitest'
import { axisLabel, bucketLabel, labelStep, scale, tickLabel } from './chart'

describe('scale', () => {
  it.each([
    // The largest amount in minor units → the top and the step, also minor.
    [100000, 100000, 50000], // 1 000
    [123400, 150000, 50000],
    [999900, 1000000, 500000],
    [35, 40, 20],
    [1, 2, 1],
    [0, 100, 100],
  ])('%d ends at %d in steps of %d', (max, top, step) => {
    const s = scale(max)
    expect(s.top).toBe(top)
    expect(s.ticks[1]).toBe(step)
    expect(s.ticks[0]).toBe(0)
    expect(s.ticks.at(-1)).toBe(top)
  })
})

describe('labels', () => {
  const b = (from: string, to: string) => ({ from, to })
  it('names a bucket in words', () => {
    expect(bucketLabel(b('2026-05-10', '2026-05-10'), 'day')).toBe('10 травня')
    expect(bucketLabel(b('2026-04-01', '2026-04-05'), 'week')).toBe('1–5 квітня')
    expect(bucketLabel(b('2026-04-27', '2026-05-03'), 'week')).toBe('27 квітня – 3 травня')
    expect(bucketLabel(b('2026-06-01', '2026-06-01'), 'week')).toBe('1 червня')
    expect(bucketLabel(b('2026-05-01', '2026-05-31'), 'month')).toBe('травень 2026')
  })
  it('is short on the axis', () => {
    expect(axisLabel(b('2026-05-10', '2026-05-10'), 'day')).toBe('10.05')
    expect(axisLabel(b('2026-04-06', '2026-04-12'), 'week')).toBe('06.04')
    expect(axisLabel(b('2026-05-01', '2026-05-31'), 'month')).toBe('тра 26')
  })
  it('never has more than seven dates on the axis', () => {
    expect([1, 7, 8, 12, 27, 31, 61].map(labelStep)).toEqual([1, 1, 2, 2, 4, 5, 9])
  })
  it('keeps the amounts of the axis compact', () => {
    const f = (n: number) => tickLabel(n).replace(/\u00a0/g, ' ')
    expect([0, 50000, 150000, 1000000, 250000000].map(f)).toEqual([
      '0',
      '500',
      '1,5 тис.',
      '10 тис.',
      '2,5 млн',
    ])
    expect(f(50)).toBe('0,5')
  })
})
