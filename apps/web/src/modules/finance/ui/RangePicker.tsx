import { formatDate } from '../../../shared/format/date'
import { containing, next, ofDate, periodLabel, previous } from '../../../shared/period/period'
import { Field } from '../../../shared/ui/Field'
import { isValidRange, matchPeriod, RANGE_KINDS, rangeErrors, rangeOf } from '../application/range'
import type { DateRange } from '../domain/finance'

const kindLabels = { day: 'День', week: 'Тиждень', month: 'Місяць' }

type Props = {
  range: DateRange
  /** Today's date and moment in the organization's time zone. */
  today: string
  now: Date
  tz: string
  /** A typed date. */
  onEdit: (range: DateRange) => void
  /** A chosen period. */
  onSelect: (range: DateRange) => void
}

/** A whole day, week or month, or any two dates; the first is read off the dates. */
export function RangePicker({ range, today, now, tz, onEdit, onSelect }: Props) {
  const errors = rangeErrors(range)
  const valid = isValidRange(range)
  const period = valid ? matchPeriod(range, tz) : undefined
  const hasToday = !valid || (range.from <= today && today <= range.to)
  const current = rangeOf(containing(period?.kind ?? 'month', now, tz))

  return (
    <div role="group" aria-label="Період" className="range-picker">
      <div role="group" aria-label="Тип періоду" className="comparison__modes">
        {RANGE_KINDS.map((kind) => (
          <button
            key={kind}
            type="button"
            aria-pressed={kind === period?.kind}
            onClick={() => onSelect(rangeOf(ofDate(kind, hasToday ? today : range.from, tz)))}
          >
            {kindLabels[kind]}
          </button>
        ))}
      </div>
      <div className="period-switcher">
        <button
          type="button"
          aria-label="Попередній"
          disabled={!period}
          onClick={() => period && onSelect(rangeOf(previous(period)))}
        >
          ‹
        </button>
        <h3 className="period-switcher__label" aria-live="polite">
          {period
            ? periodLabel(period)
            : valid
              ? `${formatDate(range.from)} – ${formatDate(range.to)}`
              : '—'}
        </h3>
        <button
          type="button"
          aria-label="Наступний"
          disabled={!period}
          onClick={() => period && onSelect(rangeOf(next(period)))}
        >
          ›
        </button>
        <button
          type="button"
          disabled={range.from === current.from && range.to === current.to}
          onClick={() => onSelect(current)}
        >
          Поточний
        </button>
      </div>
      <div className="field-grid">
        <Field
          id="finance-from"
          label="Від"
          type="date"
          value={range.from}
          onChange={(e) => onEdit({ ...range, from: e.target.value })}
          error={errors.from}
        />
        <Field
          id="finance-to"
          label="До"
          type="date"
          value={range.to}
          onChange={(e) => onEdit({ ...range, to: e.target.value })}
          error={errors.to}
        />
      </div>
    </div>
  )
}
