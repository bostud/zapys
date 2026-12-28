import { type KeyboardEvent, type PointerEvent, useEffect, useRef, useState } from 'react'
import { formatMoney } from '../../../shared/format/money'
import { axisLabel, bucketLabel, labelStep, scale, tickLabel } from '../domain/chart'
import type { Bucket, FinanceSummary } from '../domain/finance'

const SERIES = [
  { key: 'income', label: 'Дохід' },
  { key: 'expense', label: 'Витрати' },
] as const

/**
 * Income and expenses side by side for every bucket, on one scale from zero.
 * The amounts are shown under the pointer or, as a slider, with the arrow
 * keys; a visually hidden table has the same data.
 */
export function FinanceChart({ summary: { buckets, unit } }: { summary: FinanceSummary }) {
  const plot = useRef<HTMLDivElement>(null)
  const [active, setActive] = useState<number | null>(null)
  const last = buckets.length - 1
  const { top, ticks } = scale(
    Math.max(...buckets.flatMap((b) => [b.income.amount, b.expense.amount])),
  )

  // A finger leaves the values on; a tap elsewhere hides them.
  useEffect(() => {
    if (active === null) return
    const hide = (e: Event) => {
      if (!plot.current?.contains(e.target as Node)) setActive(null)
    }
    document.addEventListener('pointerdown', hide)
    return () => document.removeEventListener('pointerdown', hide)
  }, [active])

  const point = (e: PointerEvent<HTMLElement>) => {
    const { left, width } = e.currentTarget.getBoundingClientRect()
    if (width === 0) return
    const i = Math.floor(((e.clientX - left) / width) * buckets.length)
    setActive(Math.min(last, Math.max(0, i)))
  }
  const press = (e: KeyboardEvent) => {
    const at = active ?? 0
    const target: Record<string, number | null> = {
      ArrowLeft: Math.max(0, at - 1),
      ArrowDown: Math.max(0, at - 1),
      ArrowRight: Math.min(last, at + 1),
      ArrowUp: Math.min(last, at + 1),
      Home: 0,
      End: last,
      Escape: null,
    }
    if (!(e.key in target)) return
    e.preventDefault()
    setActive(target[e.key]!)
  }

  const described = buckets[active ?? 0]!
  const step = labelStep(buckets.length)

  return (
    <div className="fin-chart card">
      <ul className="fin-chart__legend" aria-label="Позначення">
        {SERIES.map((s) => (
          <li key={s.key}>
            <span className={`fin-chart__swatch fin-chart__swatch--${s.key}`} />
            {s.label}
          </li>
        ))}
      </ul>

      <div className="fin-chart__body">
        <div className="fin-chart__amounts" aria-hidden="true">
          {ticks.map((t) => (
            <span key={t}>{tickLabel(t)}</span>
          ))}
        </div>
        <div
          ref={plot}
          className="fin-chart__plot"
          role="slider"
          tabIndex={0}
          aria-label="Відрізок гістограми"
          aria-valuemin={1}
          aria-valuemax={buckets.length}
          aria-valuenow={(active ?? 0) + 1}
          aria-valuetext={`${bucketLabel(described, unit)}: дохід ${formatMoney(described.income)}, витрати ${formatMoney(described.expense)}`}
          onPointerDown={point}
          onPointerMove={point}
          onPointerLeave={(e) => e.pointerType === 'mouse' && setActive(null)}
          onFocus={() => setActive((i) => i ?? 0)}
          onBlur={() => setActive(null)}
          onKeyDown={press}
        >
          {ticks.map((t) => (
            <span
              key={t}
              className="fin-chart__line"
              style={{ bottom: `${(t / top) * 100}%` }}
              aria-hidden="true"
            />
          ))}
          {buckets.map((b, i) => (
            <div
              key={b.from}
              className={`fin-chart__bucket${i === active ? ' is-active' : ''}`}
              aria-hidden="true"
            >
              {SERIES.map((s) => (
                // The place of a zero stays empty, so income is always on the left.
                <div key={s.key} className="fin-chart__slot">
                  {b[s.key].amount > 0 && (
                    <div
                      className={`fin-chart__bar fin-chart__bar--${s.key}`}
                      style={{ height: `${(b[s.key].amount / top) * 100}%` }}
                    />
                  )}
                </div>
              ))}
            </div>
          ))}
          {active !== null && (
            <Tip
              bucket={described}
              title={bucketLabel(described, unit)}
              at={(active + 0.5) / buckets.length}
            />
          )}
        </div>
        <div className="fin-chart__dates" aria-hidden="true">
          {buckets.map((b, i) => (
            <span key={b.from}>
              {i % step === 0 && (
                <span className={(i / step) % 2 === 1 ? 'fin-chart__date--minor' : undefined}>
                  {axisLabel(b, unit)}
                </span>
              )}
            </span>
          ))}
        </div>
      </div>

      <div className="visually-hidden">
        <table aria-label="Дохід і витрати за датами">
          <thead>
            <tr>
              <th scope="col">Дата</th>
              <th scope="col">Дохід</th>
              <th scope="col">Витрати</th>
            </tr>
          </thead>
          <tbody>
            {buckets.map((b) => (
              <tr key={b.from}>
                <th scope="row">{bucketLabel(b, unit)}</th>
                <td>{formatMoney(b.income)}</td>
                <td>{formatMoney(b.expense)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  )
}

/** The amounts of a bucket, beside it on the side with more room. */
function Tip({ bucket, title, at }: { bucket: Bucket; title: string; at: number }) {
  const side = at < 0.5 ? { left: `${at * 100}%` } : { right: `${(1 - at) * 100}%` }
  return (
    <div className="fin-chart__tip" style={side} aria-hidden="true">
      <div>{title}</div>
      {SERIES.map((s) => (
        <div key={s.key} className="fin-chart__tip-row">
          <span className={`fin-chart__swatch fin-chart__swatch--${s.key}`} />
          <strong>{formatMoney(bucket[s.key])}</strong>
          <span>{s.label}</span>
        </div>
      ))}
    </div>
  )
}
