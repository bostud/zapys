import type { Money } from '../../../shared/format/money'
import type { PeriodKind } from '../../../shared/period/period'

/** Storage reports sales by week, month, quarter or year. */
export const STORAGE_PERIODS: readonly PeriodKind[] = ['week', 'month', 'quarter', 'year']

export const NAME_MAX_LENGTH = 100
export const UNIT_MAX_LENGTH = 10
export const COMMENT_MAX_LENGTH = 500
export const DEFAULT_UNIT = 'шт'

/** An item as the API returns it: per-unit prices and computed values. */
export type Item = {
  id: string
  name: string
  unit: string
  quantity: number
  buyPrice: Money
  sellPrice: Money
  /** Sell price minus buy price; negative is a loss. */
  unitProfit: Money
  /** The stock at buy prices, at sell prices, and the profit built into it. */
  stockCost: Money
  stockValue: Money
  stockProfit: Money
  /** Every unit ever received, the initial quantity included. */
  receivedTotal: number
  archived: boolean
  createdAt: string
}

export type ItemSales = {
  /** YYYY-MM-DD in the organization's zone, null without sales. */
  lastSoldDate: string | null
  sold: number
  profit: Money
}

export type ItemRow = Item & { sales: ItemSales }

export type Totals = {
  stockCost: Money
  stockValue: Money
  stockProfit: Money
  salesProfit: Money
}

export type MovementKind = 'receipt' | 'write_off' | 'sale' | 'sale_return'

export type Movement = {
  id: string
  kind: MovementKind
  /** Signed: positive into stock, negative out of it. */
  quantity: number
  unitCost: Money | null
  totalCost: Money | null
  reason: WriteOffReason | null
  comment: string | null
  saleId: string | null
  occurredAt: string
}

/** Amounts in minor units. */
export type ItemInput = {
  name: string
  unit: string
  buyPrice: number
  sellPrice: number
  /** Only when adding an item: the initial stock. */
  quantity?: number
}

export type ReceiptInput = { quantity: number; unitCost?: number; totalCost?: number }

export const WRITE_OFF_REASONS = ['defect', 'inventory', 'own_use', 'other'] as const
export type WriteOffReason = (typeof WRITE_OFF_REASONS)[number]

export type WriteOffInput = { quantity: number; reason: WriteOffReason; comment?: string }

export const STOCK_FILTERS = ['all', 'in_stock', 'out_of_stock', 'archived'] as const
export type StockFilter = (typeof STOCK_FILTERS)[number]

export const STOCK_FILTER_LABELS: Record<StockFilter, string> = {
  all: 'Усі',
  in_stock: 'Є в наявності',
  out_of_stock: 'Немає в наявності',
  archived: 'Архів',
}

/** A total cost split per unit, rounded half to even like the API; null without a quantity. */
export function unitCostOf(total: number, quantity: number): number | null {
  if (!(quantity > 0)) return null
  const q = Math.floor(total / quantity)
  const r = total - q * quantity
  if (2 * r > quantity || (2 * r === quantity && q % 2 === 1)) return q + 1
  return q
}

const MOVEMENT_LABELS: Record<MovementKind, string> = {
  receipt: 'Надходження',
  write_off: 'Списання',
  sale: 'Продаж',
  sale_return: 'Повернення',
}

export const movementLabel = (k: MovementKind) => MOVEMENT_LABELS[k]

const REASON_LABELS: Record<WriteOffReason, string> = {
  defect: 'брак',
  inventory: 'інвентаризація',
  own_use: 'власне використання',
  other: 'інше',
}

export const writeOffReasonLabel = (r: WriteOffReason) => REASON_LABELS[r]

const NBSP = ' '

/** 10 → "10 шт"; with sign: −2 → "−2 шт", 3 → "+3 шт". */
export function formatQuantity(n: number, unit: string, { sign = false } = {}): string {
  const prefix = n < 0 ? '−' : sign && n > 0 ? '+' : ''
  return `${prefix}${Math.abs(n)}${NBSP}${unit}`
}
