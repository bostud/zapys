import { describe, expect, it } from 'vitest'
import { formatCount } from './count'

describe('formatCount', () => {
  it.each([
    [0, '0'],
    [87, '87'],
    [1234, '1\u00a0234'],
    [1234567, '1\u00a0234\u00a0567'],
  ])('%i → %s', (n, text) => expect(formatCount(n)).toBe(text))
})
