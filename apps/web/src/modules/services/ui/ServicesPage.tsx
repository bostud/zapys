import { Link, useSearchParams } from 'react-router'
import { TableScroll } from '../../../shared/ui/TableScroll'
import { formatDate } from '../../../shared/format/date'
import { formatMoney } from '../../../shared/format/money'
import { dateParam } from '../../../shared/period/period'
import { PeriodSwitcher } from '../../../shared/period/PeriodSwitcher'
import { usePeriod } from '../../../shared/period/usePeriod'
import { QueryView } from '../../../shared/ui/QueryView'
import { Empty } from '../../../shared/ui/states'
import { formatDuration } from '../domain/service'
import { useServicesList } from './queries'
import { servicePath } from '../../../shared/routes'

type Props = {
  /** The organization's time zone. */
  tz: string
  /** For tests; defaults to the real clock. */
  now?: Date
}

/** «Послуги»: the catalog with usage in the selected period. */
export function ServicesPage({ tz, now }: Props) {
  const [params, setParams] = useSearchParams()
  const all = params.get('show') === 'all'
  const byCount = params.get('sort') === 'count'
  // Sets or removes one address parameter, keeping the others.
  const setParam = (key: string, value: string | null) =>
    setParams((prev) => {
      const next = new URLSearchParams(prev)
      if (value) next.set(key, value)
      else next.delete(key)
      return next
    })
  const periodState = usePeriod({ tz, defaultKind: 'month', now })
  const { period } = periodState
  const query = useServicesList({ all, period: period.kind, date: dateParam(period) })

  return (
    <section className="section">
      <div className="section__toolbar">
        <h2>Послуги</h2>
        <Link className="button" to={servicePath('/services/new')}>
          Додати послугу
        </Link>
      </div>
      <div className="filters">
        <label htmlFor="services-show">Показати</label>
        <select
          id="services-show"
          value={all ? 'all' : 'active'}
          onChange={(e) => setParam('show', e.target.value === 'all' ? 'all' : null)}
        >
          <option value="active">Активні</option>
          <option value="all">Усі</option>
        </select>
        <label htmlFor="services-sort">Сортувати</label>
        <select
          id="services-sort"
          value={byCount ? 'count' : 'name'}
          onChange={(e) => setParam('sort', e.target.value === 'count' ? 'count' : null)}
        >
          <option value="name">За назвою</option>
          <option value="count">За кількістю</option>
        </select>
      </div>
      <PeriodSwitcher state={periodState} />
      <QueryView query={query}>
        {({ items: byName }) => {
          // The API lists by name; sorting by count keeps that order on ties.
          const items = byCount ? [...byName].sort((x, y) => y.usage.count - x.usage.count) : byName
          return items.length === 0 ? (
            <Empty>{all ? 'Послуг ще немає.' : 'Активних послуг немає.'}</Empty>
          ) : (
            <TableScroll label="Послуги">
              <table aria-label="Послуги" className="data-table">
                <thead>
                  <tr>
                    <th scope="col">Назва</th>
                    <th scope="col">Вартість</th>
                    <th scope="col">Тривалість</th>
                    <th scope="col">Статус</th>
                    <th scope="col">Кількість</th>
                    <th scope="col">Остання дата</th>
                  </tr>
                </thead>
                <tbody>
                  {items.map((s) => (
                    <tr key={s.id} className={s.active ? undefined : 'is-inactive'}>
                      <td data-label="Назва">
                        <Link to={servicePath(`/services/${s.id}/edit`)}>{s.name}</Link>
                      </td>
                      <td data-label="Вартість">{formatMoney(s.price)}</td>
                      <td data-label="Тривалість">{formatDuration(s.durationMinutes)}</td>
                      <td data-label="Статус">
                        {s.active ? 'активна' : <span className="badge">неактивна</span>}
                      </td>
                      <td data-label="Кількість">
                        {s.usage.count}
                        {s.usage.mostPopular && (
                          <span className="badge badge--accent"> найпопулярніша</span>
                        )}
                      </td>
                      <td data-label="Остання дата">
                        {s.usage.lastUsedDate ? formatDate(s.usage.lastUsedDate) : '—'}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </TableScroll>
          )
        }}
      </QueryView>
    </section>
  )
}
