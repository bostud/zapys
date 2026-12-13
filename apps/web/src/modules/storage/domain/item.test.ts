import { describe, expect, it } from 'vitest'
import { formatQuantity, movementLabel, unitCostOf, writeOffReasonLabel } from './item'

describe('unitCostOf', () => {
  it('divides a total by the quantity, half to even, like the API', () => {
    expect(unitCostOf(40000, 3)).toBe(13333)
    expect(unitCostOf(20000, 3)).toBe(6667)
    expect(unitCostOf(5, 2)).toBe(2)
    expect(unitCostOf(7, 2)).toBe(4)
  })

  it('is null without a positive quantity', () => {
    expect(unitCostOf(40000, 0)).toBeNull()
  })
})

describe('labels', () => {
  it('names movements and write-off reasons', () => {
    expect(movementLabel('receipt')).toBe('Надходження')
    expect(movementLabel('write_off')).toBe('Списання')
    expect(movementLabel('sale')).toBe('Продаж')
    expect(movementLabel('sale_return')).toBe('Повернення')
    expect(writeOffReasonLabel('defect')).toBe('брак')
    expect(writeOffReasonLabel('own_use')).toBe('власне використання')
  })

  it('formats a quantity with its unit and sign', () => {
    expect(formatQuantity(10, 'шт')).toBe('10 шт')
    expect(formatQuantity(-2, 'шт', { sign: true })).toBe('−2 шт')
    expect(formatQuantity(3, 'мл', { sign: true })).toBe('+3 мл')
  })
})
