import { describe, expect, it } from 'vitest'
import { eventColors } from '../../../shared/ui/palette'
import { serviceColor } from './serviceColor'

describe('serviceColor', () => {
  it('gives one service the same colour every time', () => {
    const id = '0b9f3c4e-6a1d-4e2b-9f1a-2c3d4e5f6a7b'
    expect(serviceColor(id)).toBe(serviceColor(id))
    expect(serviceColor(id)).toBe(serviceColor(`${id}`.slice()))
  })

  it('always picks one of the palette colours', () => {
    for (const id of ['', 's1', 's2', 'Манікюр', crypto.randomUUID()]) {
      const i = serviceColor(id)
      expect(Number.isInteger(i)).toBe(true)
      expect(i).toBeGreaterThanOrEqual(0)
      expect(i).toBeLessThan(eventColors.length)
    }
  })

  it('spreads services over all colours', () => {
    const used = new Set(Array.from({ length: 100 }, () => serviceColor(crypto.randomUUID())))
    expect(used.size).toBe(eventColors.length)
  })
})
