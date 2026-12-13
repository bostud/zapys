import { describe, expect, it } from 'vitest'
import { DURATION_OPTIONS, formatDuration } from './service'

describe('formatDuration', () => {
  it.each([
    [90, '1 год 30 хв'],
    [45, '45 хв'],
    [120, '2 год'],
    [5, '5 хв'],
    [720, '12 год'],
  ])('%i → %s', (minutes, text) => {
    expect(formatDuration(minutes)).toBe(text)
  })
})

describe('DURATION_OPTIONS', () => {
  it('runs from 5 to 720 minutes in steps of 5', () => {
    expect(DURATION_OPTIONS[0]).toBe(5)
    expect(DURATION_OPTIONS.at(-1)).toBe(720)
    expect(DURATION_OPTIONS.every((m, i) => m === 5 * (i + 1))).toBe(true)
  })
})
