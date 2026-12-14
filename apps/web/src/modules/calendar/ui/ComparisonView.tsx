import { useSearchParams } from 'react-router'
import { TableScroll } from '../../../shared/ui/TableScroll'
import { formatDate } from '../../../shared/format/date'
import { formatMoney, type Money } from '../../../shared/format/money'
import {
  containing,
  dateParam,
  next,
  ofDate,
  type Period,
  periodLabel,
  previous,
} from '../../../shared/period/period'
import { QueryView } from '../../../shared/ui/QueryView'
import { Empty } from '../../../shared/ui/states'
import {
  COMPARISON_MODES,
  type Comparison,
  type ComparisonMode,
  type Diff,
  formatCountDiff,
  formatPercent,
  type MoneyDiff,
} from '../domain/comparison'
import { useComparison } from './queries'

type Props = {
  /** The organization's time zone. */
  tz: string
  /** For tests; defaults to the real clock. */
  now?: Date
}

const modeLabels: Record<ComparisonMode, string> = {
  day: 'День до дня',
  week: 'Тиждень до тижня',
  month: 'Місяць до місяця',
}

function parseMode(s: string | null): ComparisonMode | null {
  return (COMPARISON_MODES as readonly string[]).includes(s ?? '') ? (s as ComparisonMode) : null
}

function periodOr(mode: ComparisonMode, date: string | null, tz: string, fallback: Period) {
  if (!date) return fallback
  try {
    return ofDate(mode, date, tz)
  } catch {
    return fallback // a broken link compares the default periods
  }
}

/**
 * «Порівняння»: two days, weeks or months side by side. The mode, both
 * periods and the same-elapsed switch live in the address
 * (?period=&a=&b=&sameElapsed=), so links reopen the same comparison.
 */
export function ComparisonView({ tz, now }: Props) {
  const [params, setParams] = useSearchParams()
  const mode = parseMode(params.get('period')) ?? 'week'
  const current = containing(mode, now ?? new Date(), tz)
  const a = periodOr(mode, params.get('a'), tz, current)
  const b = periodOr(mode, params.get('b'), tz, previous(a))
  const sameElapsed = params.get('sameElapsed') !== 'false'

  const query = useComparison({ period: mode, a: dateParam(a), b: dateParam(b), sameElapsed })

  const update = (changes: Record<string, string>) =>
    setParams((prev) => {
      const nextParams = new URLSearchParams(prev)
      for (const [k, v] of Object.entries(changes)) nextParams.set(k, v)
      return nextParams
    })

  const selectMode = (m: ComparisonMode) => {
    const nowA = containing(m, now ?? new Date(), tz)
    update({ period: m, a: dateParam(nowA), b: dateParam(previous(nowA)) })
  }

  return (
    <div className="comparison">
      <div role="group" aria-label="Режим" className="comparison__modes">
        {COMPARISON_MODES.map((m) => (
          <button key={m} type="button" aria-pressed={m === mode} onClick={() => selectMode(m)}>
            {modeLabels[m]}
          </button>
        ))}
      </div>

      <div className="comparison__periods">
        <PeriodPicker
          name="A"
          period={a}
          to={query.data?.sameElapsed ? query.data.a.to : undefined}
          onSelect={(p) => update({ a: dateParam(p) })}
        />
        <PeriodPicker
          name="B"
          period={b}
          to={query.data?.sameElapsed ? query.data.b.to : undefined}
          onSelect={(p) => update({ b: dateParam(p) })}
        />
      </div>

      <label className="checkbox">
        <input
          type="checkbox"
          checked={sameElapsed}
          onChange={(e) => update({ sameElapsed: String(e.target.checked) })}
        />
        Однаковий відрізок
      </label>

      <QueryView query={query}>{(c) => <ComparisonTables comparison={c} />}</QueryView>
    </div>
  )
}

type PickerProps = {
  name: 'A' | 'B'
  period: Period
  /** The end the comparison was cut to, when it compares the same elapsed part. */
  to?: string
  onSelect: (p: Period) => void
}

function PeriodPicker({ name, period, to, onSelect }: PickerProps) {
  const id = `comparison-${name.toLowerCase()}`
  return (
    <fieldset className="comparison__period">
      <legend>Період {name}</legend>
      <div className="comparison__period-controls">
        <button
          type="button"
          aria-label={`Попередній період ${name}`}
          onClick={() => onSelect(previous(period))}
        >
          ‹
        </button>
        <input
          id={id}
          type="date"
          aria-label={`День у періоді ${name}`}
          value={dateParam(period)}
          onChange={(e) => {
            if (!e.target.value) return
            try {
              onSelect(ofDate(period.kind, e.target.value, period.tz))
            } catch {
              // an incomplete date while typing: keep the period
            }
          }}
        />
        <button
          type="button"
          aria-label={`Наступний період ${name}`}
          onClick={() => onSelect(next(period))}
        >
          ›
        </button>
      </div>
      <p className="comparison__label">
        {periodLabel(period)}
        {to && <span className="comparison__cut"> (до {formatDateTime(to)})</span>}
      </p>
    </fieldset>
  )
}

/** "2026-05-13T12:00:00+03:00" → "13.05.2026 12:00" (the API's time is in the organization's zone). */
function formatDateTime(rfc3339: string) {
  return `${formatDate(rfc3339)} ${rfc3339.slice(11, 16)}`
}

const signedMoney = (m: Money) => formatMoney(m, { sign: true })

function ComparisonTables({ comparison: c }: { comparison: Comparison }) {
  const { a, b, diff } = c
  const count = (label: string, va: number, vb: number, d: Diff) => (
    <tr>
      <th scope="row">{label}</th>
      <td data-label="A">{va}</td>
      <td data-label="B">{vb}</td>
      <td data-label="Різниця">{formatCountDiff(d.abs)}</td>
      <td data-label="%">{formatPercent(d.percent)}</td>
    </tr>
  )
  const money = (label: string, va: Money, vb: Money, d: MoneyDiff) => (
    <tr>
      <th scope="row">{label}</th>
      <td data-label="A">{formatMoney(va)}</td>
      <td data-label="B">{formatMoney(vb)}</td>
      <td data-label="Різниця">{signedMoney(d.abs)}</td>
      <td data-label="%">{formatPercent(d.percent)}</td>
    </tr>
  )

  return (
    <>
      <TableScroll label="Метрики">
        <table aria-label="Метрики" className="data-table comparison__table">
          <thead>
            <tr>
              <th scope="col">Метрика</th>
              <th scope="col">A</th>
              <th scope="col">B</th>
              <th scope="col">Різниця</th>
              <th scope="col">%</th>
            </tr>
          </thead>
          <tbody>
            {count('Записи', a.metrics.records, b.metrics.records, diff.records)}
            {count('Люди', a.metrics.people, b.metrics.people, diff.people)}
            {money('Виручка', a.metrics.revenue, b.metrics.revenue, diff.revenue)}
            {money(
              'Середній чек',
              a.metrics.averageCheck,
              b.metrics.averageCheck,
              diff.averageCheck,
            )}
            {count('Скасовані', a.metrics.cancelled, b.metrics.cancelled, diff.cancelled)}
          </tbody>
        </table>
      </TableScroll>

      <h3>За послугами</h3>
      {c.services.length === 0 ? (
        <Empty>У цих періодах немає записів.</Empty>
      ) : (
        <TableScroll label="Послуги">
          <table aria-label="Послуги" className="data-table comparison__table">
            <thead>
              <tr>
                <th scope="col">Послуга</th>
                <th scope="col">Записи A</th>
                <th scope="col">Записи B</th>
                <th scope="col">Різниця</th>
                <th scope="col">Виручка A</th>
                <th scope="col">Виручка B</th>
                <th scope="col">Різниця</th>
              </tr>
            </thead>
            <tbody>
              {c.services.map((s) => (
                <tr key={s.id}>
                  <th scope="row">{s.name}</th>
                  <td data-label="Записи A">{s.a.records}</td>
                  <td data-label="Записи B">{s.b.records}</td>
                  <td data-label="Різниця">{formatCountDiff(s.diff.records.abs)}</td>
                  <td data-label="Виручка A">{formatMoney(s.a.revenue)}</td>
                  <td data-label="Виручка B">{formatMoney(s.b.revenue)}</td>
                  <td data-label="Різниця">{signedMoney(s.diff.revenue.abs)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </TableScroll>
      )}
    </>
  )
}
