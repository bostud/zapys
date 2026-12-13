import type { Money } from '../../../shared/format/money'

export type Service = {
  id: string
  name: string
  price: Money
  durationMinutes: number
  active: boolean
  createdAt: string
}

/** A service's usage in the selected period. */
export type Usage = {
  count: number
  /** Date of the last use ever ("2026-05-14"), or null. */
  lastUsedDate: string | null
  mostPopular: boolean
}

export type ServiceRow = Service & { usage: Usage }

export type ServiceInput = {
  name: string
  /** Minor units. */
  price: number
  durationMinutes: number
}

export const NAME_MAX_LENGTH = 100

/** 5, 10, … 720 minutes. */
export const DURATION_OPTIONS = Array.from({ length: 720 / 5 }, (_, i) => 5 * (i + 1))

/** 90 → "1 год 30 хв". */
export function formatDuration(minutes: number): string {
  const h = Math.floor(minutes / 60)
  const m = minutes % 60
  return [h && `${h} год`, m && `${m} хв`].filter(Boolean).join(' ')
}
