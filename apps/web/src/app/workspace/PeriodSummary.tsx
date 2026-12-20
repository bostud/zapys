import { Link, useSearchParams } from 'react-router'
import { SUMMARY_PERIODS, type SummaryPeriod } from '../../modules/calendar/domain/summary'
import { useCalendarSummary } from '../../modules/calendar/ui/queries'
import { formatMoney } from '../../shared/format/money'
import { containing, type Period, periodLabel } from '../../shared/period/period'
import { servicePath } from '../../shared/routes'

type Props = { tz: string; now: Date; today: string }

const DEFAULT: SummaryPeriod = 'week'

const OPTIONS: Record<SummaryPeriod, string> = {
  day: 'Сьогодні',
  week: 'Цей тиждень',
  month: 'Цей місяць',
}

/** Only day, week and month; anything else in the address means the week. */
function parsePeriod(s: string | null): SummaryPeriod {
  return (SUMMARY_PERIODS as readonly string[]).includes(s ?? '') ? (s as SummaryPeriod) : DEFAULT
}

/**
 * «Підсумок» on the home page (home-dashboard spec): calendar summary of the
 * chosen current period, kept in the address as ?period=. The period list
 * sits outside the link to the calendar.
 */
export function PeriodSummary({ tz, now, today }: Props) {
  const [params, setParams] = useSearchParams()
  const kind = parsePeriod(params.get('period'))
  const summary = useCalendarSummary(kind)
  // The previous period's numbers stay shown (dimmed) while the chosen one loads.
  const data = summary.data
  const current = data?.period.period === kind ? data : undefined

  const period: Period = current
    ? { kind, from: new Date(current.period.from), to: new Date(current.period.to), tz }
    : containing(kind, now, tz)

  function choose(next: SummaryPeriod) {
    setParams(
      (prev) => {
        const p = new URLSearchParams(prev)
        if (next === DEFAULT) p.delete('period')
        else p.set('period', next)
        return p
      },
      { replace: true },
    )
  }

  const dash = '—'
  return (
    <section
      className={`card summary${data && !current ? ' summary--stale' : ''}`}
      aria-labelledby="summary-title"
    >
      <div className="summary__head">
        <div>
          <h3 id="summary-title" className="summary__title">
            Підсумок
          </h3>
          <p className="summary__range">{periodLabel(period)}</p>
        </div>
        <select
          className="summary__period"
          aria-label="Період підсумку"
          value={kind}
          onChange={(e) => choose(e.target.value as SummaryPeriod)}
        >
          {SUMMARY_PERIODS.map((p) => (
            <option key={p} value={p}>
              {OPTIONS[p]}
            </option>
          ))}
        </select>
      </div>
      <Link className="summary__body" to={servicePath(`/calendar?view=${kind}&date=${today}`)}>
        <dl className="summary__stats">
          <div className="summary__stat">
            <dt>Записи</dt>
            {data ? (
              <dd>
                <span>{data.records.finished} завершено</span>
                <span>{data.records.upcoming} попереду</span>
              </dd>
            ) : (
              <dd>{dash}</dd>
            )}
          </div>
          <div className="summary__stat">
            <dt>Послуги</dt>
            {data ? (
              <dd>
                <span>{formatMoney(data.revenue.finished)} завершено</span>
                <span>{formatMoney(data.revenue.upcoming)} попереду</span>
              </dd>
            ) : (
              <dd>{dash}</dd>
            )}
          </div>
          <div className="summary__stat">
            <dt>Люди</dt>
            <dd>{data ? `${data.people.finished} / ${data.people.planned}` : dash}</dd>
          </div>
        </dl>
      </Link>
    </section>
  )
}
