import { isIsoDate } from '../../../shared/format/date'
import { parseMoneyInput } from '../../../shared/format/money'
import type { ExpensesQuery } from './ports'

/** The filters as typed; an empty string means "not set". */
export type ExpenseFilters = { from: string; to: string; min: string; max: string; q: string }

export const NO_FILTERS: ExpenseFilters = { from: '', to: '', min: '', max: '', q: '' }

const KEYS = ['from', 'to', 'min', 'max', 'q'] as const

export function readFilters(params: URLSearchParams): ExpenseFilters {
  const get = (key: string) => params.get(key) ?? ''
  const date = (key: string) => (isIsoDate(get(key)) ? get(key) : '')
  return { from: date('from'), to: date('to'), min: get('min'), max: get('max'), q: get('q') }
}

/** Address parameters of the filters, without the ones not set. */
export function filterParams(filters: ExpenseFilters): URLSearchParams {
  return new URLSearchParams(KEYS.flatMap((k) => (filters[k] ? [[k, filters[k]]] : [])))
}

export const isFiltered = (filters: ExpenseFilters) => KEYS.some((k) => filters[k].trim() !== '')

/** undefined: not set; null: not an amount. */
function amount(text: string): number | null | undefined {
  if (!text.trim()) return undefined
  const minor = parseMoneyInput(text)
  return Number.isSafeInteger(minor) ? minor : null
}

/** Field → message for filters that cannot be applied. */
export function filterErrors(f: ExpenseFilters): Partial<Record<keyof ExpenseFilters, string>> {
  const errors: ReturnType<typeof filterErrors> = {}
  const [min, max] = [amount(f.min), amount(f.max)]
  if (min === null) errors.min = 'Вкажіть суму, наприклад 600 або 600,50'
  if (max === null) errors.max = 'Вкажіть суму, наприклад 600 або 600,50'
  if (min != null && max != null && min > max) errors.min = 'Сума «від» більша за «до»'
  if (f.from && f.to && f.from > f.to) errors.from = 'Дата «від» пізніша за «до»'
  return errors
}

export function toQuery(f: ExpenseFilters, page: number): ExpensesQuery {
  return {
    from: f.from || undefined,
    to: f.to || undefined,
    minAmount: amount(f.min) ?? undefined,
    maxAmount: amount(f.max) ?? undefined,
    q: f.q.trim() || undefined,
    page,
  }
}
