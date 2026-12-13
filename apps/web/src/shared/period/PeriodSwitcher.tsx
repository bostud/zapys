import { containing, next, PERIOD_KINDS, type PeriodKind, periodLabel, previous } from './period'
import type { PeriodState } from './usePeriod'

const kindLabels: Record<PeriodKind, string> = {
  day: 'День',
  week: 'Тиждень',
  month: 'Місяць',
  quarter: 'Квартал',
  year: 'Рік',
}

/** Period kind, previous/next/current, and the selected period in words. */
export function PeriodSwitcher({
  state,
  kinds = PERIOD_KINDS,
}: {
  state: PeriodState
  /** The kinds to offer (all by default). */
  kinds?: readonly PeriodKind[]
}) {
  const { period, current, select } = state
  const isCurrent = period.kind === current.kind && period.from.getTime() === current.from.getTime()

  return (
    <div className="period-switcher">
      <label htmlFor="period-kind">Період</label>
      <select
        id="period-kind"
        value={period.kind}
        // The new period is the one of that kind containing the shown start.
        onChange={(e) => select(containing(e.target.value as PeriodKind, period.from, period.tz))}
      >
        {kinds.map((k) => (
          <option key={k} value={k}>
            {kindLabels[k]}
          </option>
        ))}
      </select>
      <button type="button" onClick={() => select(previous(period))} aria-label="Попередній">
        ‹
      </button>
      <h3 className="period-switcher__label" aria-live="polite">
        {periodLabel(period)}
      </h3>
      <button type="button" onClick={() => select(next(period))} aria-label="Наступний">
        ›
      </button>
      <button type="button" onClick={() => select(current)} disabled={isCurrent}>
        Поточний
      </button>
    </div>
  )
}
