import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { allocate, applyDiscount, calculate, type Discount, type DiscountKind } from './sale'

// The same examples the API's sales domain is tested on, from the repository
// root (Vitest runs in apps/web). Read at run time, so the app's type check
// does not need the file (the Docker build context is apps/web only).
type Fixture = {
  discounts: {
    name: string
    subtotal: number
    kind: DiscountKind
    percent?: number
    amount?: number
    finalPrice?: number
    discount?: number
    final?: number
    error?: string
  }[]
  allocations: { name: string; total: number; parts: number[]; want: number[] }[]
  profit: {
    lines: { quantity: number; unitPrice: number; unitCost: number }[]
    percent: number
    subtotal: number
    final: number
    cost: number
    profit: number
    lineFinals: number[]
    lineProfits: number[]
  }
}

const fixture = JSON.parse(
  readFileSync(resolve(process.cwd(), '../../testdata/sales-discounts.json'), 'utf8'),
) as Fixture

describe('applyDiscount', () => {
  it.each(fixture.discounts)('$name', (c) => {
    const discount: Discount = {
      kind: c.kind,
      percent: c.percent ?? null,
      amount: c.amount ?? null,
      finalPrice: c.finalPrice ?? null,
    }
    const got = applyDiscount(c.subtotal, discount)
    if (c.error) {
      expect(got).toBeNull()
    } else {
      expect(got).toBe(c.discount)
      expect(c.subtotal - (got ?? 0)).toBe(c.final)
    }
  })

  it('needs a value for the kind it names', () => {
    expect(
      applyDiscount(1000, { kind: 'percent', percent: null, amount: null, finalPrice: null }),
    ).toBeNull()
    expect(
      applyDiscount(1000, { kind: 'none', percent: null, amount: null, finalPrice: null }),
    ).toBe(0)
  })

  it('takes only a whole percent', () => {
    expect(
      applyDiscount(1000, { kind: 'percent', percent: 2.5, amount: null, finalPrice: null }),
    ).toBeNull()
  })
})

describe('allocate', () => {
  it.each(fixture.allocations)('$name', ({ total, parts, want }) => {
    const got = allocate(total, parts)
    expect(got).toEqual(want)
    expect(got.reduce((a, b) => a + b, 0)).toBe(total)
  })
})

describe('calculate', () => {
  it('gives the subtotal, discount, final price, cost and profit', () => {
    const p = fixture.profit
    const got = calculate(p.lines, {
      kind: 'percent',
      percent: p.percent,
      amount: null,
      finalPrice: null,
    })
    expect(got).toEqual({
      subtotal: p.subtotal,
      discount: p.subtotal - p.final,
      final: p.final,
      cost: p.cost,
      profit: p.profit,
      lineFinals: p.lineFinals,
      lineProfits: p.lineProfits,
      discountValid: true,
    })
  })

  it('can make a loss', () => {
    const got = calculate([{ quantity: 1, unitPrice: 10000, unitCost: 12000 }], {
      kind: 'none',
      percent: null,
      amount: null,
      finalPrice: null,
    })
    expect(got.profit).toBe(-2000)
  })

  it('keeps the subtotal when the discount is invalid', () => {
    const got = calculate([{ quantity: 1, unitPrice: 10000, unitCost: 0 }], {
      kind: 'amount',
      percent: null,
      amount: 20000,
      finalPrice: null,
    })
    expect(got).toMatchObject({ subtotal: 10000, discount: 0, final: 10000, discountValid: false })
  })
})
