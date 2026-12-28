// Axis and labels of the income and expenses histogram.
import { MONTHS, MONTHS_GENITIVE } from '../../../shared/period/period'
import type { BucketUnit, DateRange } from './finance'

const MAX_INTERVALS = 3
const MAX_DATES = 7

/**
 * A round axis from zero up to at least `max`, in minor units: the smallest
 * 1/2/5 step that needs no more than three intervals.
 */
export function scale(max: number): { top: number; ticks: number[] } {
  if (max <= 0) return { top: 100, ticks: [0, 100] }
  let step = 1
  for (let i = 0; Math.ceil(max / step) > MAX_INTERVALS; i++) {
    step = [1, 2, 5][(i + 1) % 3]! * 10 ** Math.floor((i + 1) / 3)
  }
  const intervals = Math.max(2, Math.ceil(max / step))
  return { top: step * intervals, ticks: Array.from({ length: intervals + 1 }, (_, i) => i * step) }
}

const compact = new Intl.NumberFormat('uk-UA', { notation: 'compact', maximumFractionDigits: 2 })

/** An axis amount in whole currency units: 150000 → «1,5 тис.». */
export const tickLabel = (minor: number) => compact.format(minor / 100)

const parts = (date: string) => date.split('-').map(Number) as [number, number, number]

/** A bucket in words: «10 травня», «27 квітня – 3 травня», «травень 2026». */
export function bucketLabel({ from, to }: DateRange, unit: BucketUnit): string {
  const [year, month, day] = parts(from)
  if (unit === 'month') return `${MONTHS[month - 1]} ${year}`
  const [, lastMonth, lastDay] = parts(to)
  const start = `${day} ${MONTHS_GENITIVE[month - 1]}`
  if (from === to) return start
  if (month === lastMonth) return `${day}–${lastDay} ${MONTHS_GENITIVE[month - 1]}`
  return `${start} – ${lastDay} ${MONTHS_GENITIVE[lastMonth - 1]}`
}

/** A bucket under the axis: its first day «10.05», or the month «тра 26». */
export function axisLabel({ from }: DateRange, unit: BucketUnit): string {
  const [year, month] = parts(from)
  if (unit === 'month')
    return `${MONTHS[month - 1]!.slice(0, 3)} ${String(year % 100).padStart(2, '0')}`
  return `${from.slice(8)}.${from.slice(5, 7)}`
}

/** Every which bucket has a date, so that the axis has at most seven. */
export const labelStep = (buckets: number) => Math.ceil(buckets / MAX_DATES)
