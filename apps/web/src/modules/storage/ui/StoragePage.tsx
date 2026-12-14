import { useEffect, useState } from 'react'
import { Link, useSearchParams } from 'react-router'
import { TableScroll } from '../../../shared/ui/TableScroll'
import { formatDate } from '../../../shared/format/date'
import { formatMoney } from '../../../shared/format/money'
import { useDebounced } from '../../../shared/hooks/useDebounced'
import { dateParam } from '../../../shared/period/period'
import { PeriodSwitcher } from '../../../shared/period/PeriodSwitcher'
import { usePeriod } from '../../../shared/period/usePeriod'
import { QueryView } from '../../../shared/ui/QueryView'
import { Empty } from '../../../shared/ui/states'
import {
  formatQuantity,
  STOCK_FILTER_LABELS,
  STOCK_FILTERS,
  type StockFilter,
  STORAGE_PERIODS,
} from '../domain/item'
import { MoneyCell } from './MoneyCell'
import { useStorageList } from './queries'
import { servicePath } from '../../../shared/routes'

type Props = {
  /** The organization's time zone. */
  tz: string
  /** For tests; defaults to the real clock. */
  now?: Date
}

const parseFilter = (s: string | null): StockFilter =>
  (STOCK_FILTERS as readonly string[]).includes(s ?? '') ? (s as StockFilter) : 'all'

/** «Склад»: items with stock, prices, values and sales in the selected period. */
export function StoragePage({ tz, now }: Props) {
  const [params, setParams] = useSearchParams()
  const filter = parseFilter(params.get('filter'))
  const [text, setText] = useState(params.get('q') ?? '')
  const q = useDebounced(text.trim(), 250)
  const periodState = usePeriod({ tz, defaultKind: 'month', kinds: STORAGE_PERIODS, now })
  const { period } = periodState
  const query = useStorageList({ q, filter, period: period.kind, date: dateParam(period) })

  const setParam = (key: string, value: string | null, replace = false) =>
    setParams(
      (prev) => {
        const next = new URLSearchParams(prev)
        if (value) next.set(key, value)
        else next.delete(key)
        return next
      },
      { replace },
    )

  // Keep the search in the address, so back/forward and reloads keep it.
  useEffect(() => {
    setParams(
      (prev) => {
        const next = new URLSearchParams(prev)
        if (q) next.set('q', q)
        else next.delete('q')
        return next
      },
      { replace: true },
    )
  }, [q, setParams])

  return (
    <section className="section">
      <div className="section__toolbar">
        <h2>Склад</h2>
        <Link className="button" to={servicePath('/storage/new')}>
          Додати товар
        </Link>
      </div>
      <div className="filters">
        <input
          type="search"
          aria-label="Пошук товарів"
          placeholder="Назва товару"
          value={text}
          onChange={(e) => setText(e.target.value)}
        />
        <label htmlFor="storage-filter">Показати</label>
        <select
          id="storage-filter"
          value={filter}
          onChange={(e) => setParam('filter', e.target.value === 'all' ? null : e.target.value)}
        >
          {STOCK_FILTERS.map((f) => (
            <option key={f} value={f}>
              {STOCK_FILTER_LABELS[f]}
            </option>
          ))}
        </select>
      </div>
      <PeriodSwitcher state={periodState} kinds={STORAGE_PERIODS} />
      <QueryView query={query}>
        {({ items, totals }) =>
          items.length === 0 ? (
            <Empty>{q || filter !== 'all' ? 'Нічого не знайдено.' : 'Товарів ще немає.'}</Empty>
          ) : (
            <TableScroll label="Склад">
              <table aria-label="Склад" className="data-table storage-table">
                <thead>
                  <tr>
                    <th scope="col">Назва</th>
                    <th scope="col">Залишок</th>
                    <th scope="col">Закупівля</th>
                    <th scope="col">Продаж</th>
                    <th scope="col">Прибуток з одиниці</th>
                    <th scope="col">Залишок за закупівлею</th>
                    <th scope="col">Залишок за продажем</th>
                    <th scope="col">Закладений прибуток</th>
                    <th scope="col">Останній продаж</th>
                    <th scope="col">Продано</th>
                    <th scope="col">Прибуток за період</th>
                  </tr>
                </thead>
                <tbody>
                  {items.map((it) => (
                    <tr key={it.id} className={it.archived ? 'is-inactive' : undefined}>
                      <th scope="row">
                        <Link to={servicePath(`/storage/${it.id}`)}>{it.name}</Link>
                      </th>
                      <td data-label="Залишок">{formatQuantity(it.quantity, it.unit)}</td>
                      <td data-label="Закупівля">{formatMoney(it.buyPrice)}</td>
                      <td data-label="Продаж">{formatMoney(it.sellPrice)}</td>
                      <MoneyCell value={it.unitProfit} label="Прибуток з одиниці" />
                      <td data-label="Залишок за закупівлею">{formatMoney(it.stockCost)}</td>
                      <td data-label="Залишок за продажем">{formatMoney(it.stockValue)}</td>
                      <MoneyCell value={it.stockProfit} label="Закладений прибуток" />
                      <td data-label="Останній продаж">
                        {it.sales.lastSoldDate ? formatDate(it.sales.lastSoldDate) : '—'}
                      </td>
                      <td data-label="Продано">{it.sales.sold}</td>
                      <MoneyCell value={it.sales.profit} label="Прибуток за період" />
                    </tr>
                  ))}
                </tbody>
                <tfoot>
                  <tr>
                    <th scope="row">Разом</th>
                    <td />
                    <td />
                    <td />
                    <td />
                    <td data-label="Залишок за закупівлею">{formatMoney(totals.stockCost)}</td>
                    <td data-label="Залишок за продажем">{formatMoney(totals.stockValue)}</td>
                    <MoneyCell value={totals.stockProfit} label="Закладений прибуток" />
                    <td />
                    <td />
                    <MoneyCell value={totals.salesProfit} label="Прибуток за період" />
                  </tr>
                </tfoot>
              </table>
            </TableScroll>
          )
        }
      </QueryView>
    </section>
  )
}
