import { useCallback, useMemo } from 'react'
import { useSearchParams } from 'react-router'
import {
  containing,
  dateParam,
  ofDate,
  parsePeriodKind,
  type Period,
  type PeriodKind,
} from './period'

export type PeriodState = {
  /** The selected period (from the address, else the current one). */
  period: Period
  /** The period containing "now". */
  current: Period
  /** Selects a period, keeping it in the address (?period=&date=). */
  select: (p: Period) => void
}

type Options = {
  /** The organization's time zone. */
  tz: string
  defaultKind: PeriodKind
  /** The kinds the page offers; another kind in the address is ignored. */
  kinds?: readonly PeriodKind[]
  /** For tests; defaults to the real clock. */
  now?: Date
}

/** The reporting period of a page, stored in its address so links reopen it. */
export function usePeriod({ tz, defaultKind, kinds, now }: Options): PeriodState {
  const [params, setParams] = useSearchParams()
  const parsed = parsePeriodKind(params.get('period'))
  const kindParam = parsed && (!kinds || kinds.includes(parsed)) ? parsed : null
  const dateValue = params.get('date')
  const nowMs = (now ?? new Date()).getTime()

  const current = useMemo(
    () => containing(kindParam ?? defaultKind, new Date(nowMs), tz),
    [kindParam, defaultKind, nowMs, tz],
  )
  const period = useMemo(() => {
    if (!kindParam || !dateValue) return current
    try {
      return ofDate(kindParam, dateValue, tz)
    } catch {
      return current // a broken link opens the current period
    }
  }, [kindParam, dateValue, tz, current])

  const select = useCallback(
    (p: Period) =>
      setParams((prev) => {
        const nextParams = new URLSearchParams(prev)
        nextParams.set('period', p.kind)
        nextParams.set('date', dateParam(p))
        return nextParams
      }),
    [setParams],
  )

  return { period, current, select }
}
