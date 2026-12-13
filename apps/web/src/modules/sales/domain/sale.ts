import type { Money } from '../../../shared/format/money'

/**
 * Sales: the same calculation as the API (sales domain), for the live
 * figures of the sale form. The API's figures are final. Amounts are minor
 * units.
 */

export const DISCOUNT_KINDS = ['none', 'percent', 'amount', 'final_price'] as const
export type DiscountKind = (typeof DISCOUNT_KINDS)[number]

export const DISCOUNT_LABELS: Record<DiscountKind, string> = {
  none: 'Без знижки',
  percent: 'Відсоток',
  amount: 'Сума',
  final_price: 'Кінцева ціна',
}

/** The discount as entered: only the value of its kind is used. */
export type Discount = {
  kind: DiscountKind
  percent: number | null
  amount: number | null
  finalPrice: number | null
}

export const NO_DISCOUNT: Discount = { kind: 'none', percent: null, amount: null, finalPrice: null }

const within = (v: number | null, subtotal: number) =>
  v !== null && Number.isInteger(v) && v >= 0 && v <= subtotal

/**
 * The discount off the subtotal, or null when it is invalid: a whole
 * percent 0–100 rounds half up; an amount or a final price stays within the
 * subtotal.
 */
export function applyDiscount(subtotal: number, d: Discount): number | null {
  switch (d.kind) {
    case 'none':
      return 0
    case 'percent': {
      const p = d.percent
      if (p === null || !Number.isInteger(p) || p < 0 || p > 100) return null
      return Math.floor((subtotal * p + 50) / 100)
    }
    case 'amount':
      return within(d.amount, subtotal) ? d.amount : null
    case 'final_price':
      return within(d.finalPrice, subtotal) ? subtotal - (d.finalPrice ?? 0) : null
  }
}

/**
 * Splits total in proportion to parts without losing a minor unit: shares
 * round down, and what is left goes one unit at a time to the largest
 * remainders (the earlier part on a tie).
 */
export function allocate(total: number, parts: number[]): number[] {
  const sum = parts.reduce((a, b) => a + b, 0)
  if (sum === 0) return parts.map(() => 0)
  const shares = parts.map((p) => Math.floor((total * p) / sum))
  const remainders = parts.map((p, i) => total * p - (shares[i] ?? 0) * sum)
  let left = total - shares.reduce((a, b) => a + b, 0)
  while (left > 0) {
    let best = 0
    remainders.forEach((r, i) => {
      if (r > (remainders[best] ?? 0)) best = i
    })
    shares[best] = (shares[best] ?? 0) + 1
    remainders[best] = -1
    left--
  }
  return shares
}

export type LineFigures = { quantity: number; unitPrice: number; unitCost: number }

export type Figures = {
  subtotal: number
  discount: number
  final: number
  cost: number
  profit: number
  lineFinals: number[]
  lineProfits: number[]
  /** False when the discount does not apply (then there is none). */
  discountValid: boolean
}

/** A sale's figures; an invalid discount counts as none. */
export function calculate(lines: LineFigures[], d: Discount): Figures {
  const subtotals = lines.map((l) => l.quantity * l.unitPrice)
  const costs = lines.map((l) => l.quantity * l.unitCost)
  const subtotal = subtotals.reduce((a, b) => a + b, 0)
  const cost = costs.reduce((a, b) => a + b, 0)
  const applied = applyDiscount(subtotal, d)
  const discount = applied ?? 0
  const final = subtotal - discount
  const lineFinals = allocate(final, subtotals)
  return {
    subtotal,
    discount,
    final,
    cost,
    profit: final - cost,
    lineFinals,
    lineProfits: lineFinals.map((f, i) => f - (costs[i] ?? 0)),
    discountValid: applied !== null,
  }
}

// --- API shapes --------------------------------------------------------------

export type SaleStatus = 'completed' | 'cancelled'

export type SaleLine = {
  itemId: string
  itemName: string
  quantity: number
  unitPrice: Money
  unitCost: Money
  subtotal: Money
  /** The line's share of the final price. */
  final: Money
  cost: Money
  profit: Money
}

export type Sale = {
  id: string
  person: { id: string; fullName: string }
  /** RFC 3339 with the organization's offset. */
  soldAt: string
  status: SaleStatus
  cancelledAt: string | null
  discount: { kind: DiscountKind; percent: number | null }
  subtotal: Money
  discountAmount: Money
  final: Money
  cost: Money
  profit: Money
  lines: SaleLine[]
}

export type SalesTotals = {
  count: number
  revenue: Money
  discount: Money
  cost: Money
  profit: Money
}

export type SalesList = { items: Sale[]; totals: SalesTotals }

/** An item a sale wants more of than there is (409 insufficient_stock). */
export type ShortItem = { itemId: string; name: string; available: number }

export type SaleInput = {
  personId: string
  /** RFC 3339; the API's now when absent. */
  soldAt?: string
  lines: { itemId: string; quantity: number; unitPrice?: number }[]
  discount: { kind: DiscountKind; percent?: number; amount?: number; finalPrice?: number }
}

/** The API's discount input for a discount as entered. */
export function discountInput(d: Discount): SaleInput['discount'] {
  switch (d.kind) {
    case 'none':
      return { kind: 'none' }
    case 'percent':
      return { kind: 'percent', percent: d.percent ?? undefined }
    case 'amount':
      return { kind: 'amount', amount: d.amount ?? undefined }
    case 'final_price':
      return { kind: 'final_price', finalPrice: d.finalPrice ?? undefined }
  }
}
