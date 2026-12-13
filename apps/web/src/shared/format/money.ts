/** An amount as the API sends it: integer minor units in a currency. */
export type Money = { amount: number; currency: string }

const symbols: Record<string, string> = { UAH: 'грн' }
const NBSP = ' '

const number = new Intl.NumberFormat('uk-UA', {
  minimumFractionDigits: 2,
  maximumFractionDigits: 2,
})

/**
 * 60000 UAH → "600,00 грн". Spaces are non-breaking, so an amount never
 * wraps. With sign, positive amounts get "+" (for differences).
 */
export function formatMoney(m: Money, { sign = false } = {}): string {
  const abs = number.format(Math.abs(m.amount) / 100).replace(/\s/g, NBSP)
  const prefix = m.amount < 0 ? '−' : sign && m.amount > 0 ? '+' : ''
  return `${prefix}${abs}${NBSP}${symbols[m.currency] ?? m.currency}`
}

/** "600,50" / "600.5" / "1 200" → minor units; null if not a valid amount ≥ 0. */
export function parseMoneyInput(text: string): number | null {
  const m = /^(\d+)(?:[.,](\d{1,2}))?$/.exec(text.replace(/\s/g, ''))
  if (!m) return null
  return Number(m[1]) * 100 + Number((m[2] ?? '').padEnd(2, '0'))
}

/** Minor units → editable text: 60050 → "600,50". */
export function formatMoneyInput(minor: number): string {
  return `${Math.trunc(minor / 100)},${String(minor % 100).padStart(2, '0')}`
}
