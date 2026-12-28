import { Link, useSearchParams } from 'react-router'
import { TableScroll } from '../../../shared/ui/TableScroll'
import { formatMoney } from '../../../shared/format/money'
import { dateParam } from '../../../shared/period/period'
import { PeriodSwitcher } from '../../../shared/period/PeriodSwitcher'
import { usePeriod } from '../../../shared/period/usePeriod'
import { QueryView } from '../../../shared/ui/QueryView'
import { Empty } from '../../../shared/ui/states'
import type { PersonRef } from '../../people/domain/person'
import { PersonPicker } from '../../people/ui/PersonPicker'
import { MoneyCell } from '../../storage/ui/MoneyCell'
import { Figures } from '../../../shared/ui/Figures'
import { formatSoldAt } from './format'
import { useSalesList } from './queries'
import { servicePath } from '../../../shared/routes'

type Props = {
  /** The organization's time zone. */
  tz: string
  /** For tests; defaults to the real clock. */
  now?: Date
}

/** «Продажі»: the sales of a period, newest first, with their totals. */
export function SalesPage({ tz, now }: Props) {
  const [params, setParams] = useSearchParams()
  const periodState = usePeriod({ tz, defaultKind: 'month', now })
  const { period } = periodState
  const personId = params.get('person') ?? ''
  const buyer: PersonRef | null = personId
    ? { id: personId, fullName: params.get('personName') ?? '', archived: false }
    : null
  const query = useSalesList({
    period: period.kind,
    date: dateParam(period),
    personId: personId || undefined,
  })

  const setBuyer = (p: PersonRef | null) =>
    setParams((prev) => {
      const next = new URLSearchParams(prev)
      if (p) {
        next.set('person', p.id)
        next.set('personName', p.fullName)
      } else {
        next.delete('person')
        next.delete('personName')
      }
      return next
    })

  return (
    <section className="section">
      <div className="section__toolbar">
        <h2>Продажі</h2>
        <Link className="button" to={servicePath('/sales/new')}>
          Оформити продаж
        </Link>
      </div>
      <div className="filters">
        <PersonPicker key={personId} label="Покупець" value={buyer} onChange={setBuyer} />
      </div>
      <PeriodSwitcher state={periodState} />
      <QueryView query={query}>
        {({ items, totals }) => (
          <>
            <Figures
              label="Підсумки"
              figures={[
                { label: 'Продажів', value: totals.count },
                { label: 'Виручка', value: formatMoney(totals.revenue) },
                { label: 'Знижки', value: formatMoney(totals.discount) },
                { label: 'Собівартість', value: formatMoney(totals.cost) },
                {
                  label: 'Прибуток',
                  value: formatMoney(totals.profit),
                  loss: totals.profit.amount < 0,
                },
              ]}
            />
            {items.length === 0 ? (
              <Empty>У цьому періоді продажів немає.</Empty>
            ) : (
              <TableScroll label="Продажі">
                <table aria-label="Продажі" className="data-table sales-table">
                  <thead>
                    <tr>
                      <th scope="col">Дата</th>
                      <th scope="col">Покупець</th>
                      <th scope="col">Позицій</th>
                      <th scope="col">До сплати</th>
                      <th scope="col">Прибуток</th>
                      <th scope="col">Стан</th>
                    </tr>
                  </thead>
                  <tbody>
                    {items.map((s) => {
                      const cancelled = s.status === 'cancelled'
                      return (
                        <tr key={s.id} className={cancelled ? 'is-inactive' : undefined}>
                          <th scope="row">
                            <Link to={servicePath(`/sales/${s.id}`)}>{formatSoldAt(s.soldAt)}</Link>
                          </th>
                          <td data-label="Покупець">{s.person.fullName}</td>
                          <td data-label="Позицій">{s.lines.length}</td>
                          <td data-label="До сплати">{formatMoney(s.final)}</td>
                          <MoneyCell value={s.profit} label="Прибуток" />
                          <td data-label="Стан">{cancelled ? 'скасовано' : ''}</td>
                        </tr>
                      )
                    })}
                  </tbody>
                </table>
              </TableScroll>
            )}
          </>
        )}
      </QueryView>
    </section>
  )
}
