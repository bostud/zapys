import { Link, useParams } from 'react-router'
import { TableScroll } from '../../../shared/ui/TableScroll'
import { ApiError } from '../../../shared/api/client'
import { formatDate } from '../../../shared/format/date'
import { formatMoney } from '../../../shared/format/money'
import { QueryView } from '../../../shared/ui/QueryView'
import { Empty } from '../../../shared/ui/states'
import {
  formatQuantity,
  type Item,
  type Movement,
  movementLabel,
  writeOffReasonLabel,
} from '../domain/item'
import { useItem, useMovements, useSetArchived } from './queries'
import { servicePath } from '../../../shared/routes'

/** An item's card: values, «усього надійшло», history and actions. */
export function ItemPage() {
  const { id = '' } = useParams()
  const query = useItem(id)
  if (query.error instanceof ApiError && query.error.status === 404) return <ItemNotFound />
  return <QueryView query={query}>{(item) => <ItemCard item={item} />}</QueryView>
}

function ItemCard({ item }: { item: Item }) {
  const setArchived = useSetArchived(item.id)
  const values: [string, string, boolean?][] = [
    ['Залишок', formatQuantity(item.quantity, item.unit)],
    ['Усього надійшло', formatQuantity(item.receivedTotal, item.unit)],
    ['Ціна закупівлі', formatMoney(item.buyPrice)],
    ['Ціна продажу', formatMoney(item.sellPrice)],
    ['Прибуток з одиниці', formatMoney(item.unitProfit), item.unitProfit.amount < 0],
    ['Залишок за закупівлею', formatMoney(item.stockCost)],
    ['Залишок за продажем', formatMoney(item.stockValue)],
    ['Закладений прибуток', formatMoney(item.stockProfit), item.stockProfit.amount < 0],
  ]
  return (
    <section className="section">
      <p>
        <Link to={servicePath('/storage')}>← Склад</Link>
      </p>
      <div className="section__toolbar">
        <h2>{item.name}</h2>
        {item.archived && <span className="badge">В архіві</span>}
      </div>
      <section aria-label="Значення">
        <dl className="values">
          {values.map(([label, value, loss]) => (
            <div key={label}>
              <dt>{label}</dt>
              <dd className={loss ? 'is-loss' : undefined}>{value}</dd>
            </div>
          ))}
        </dl>
      </section>
      <div className="actions">
        <Link className="button" to={servicePath(`/storage/${item.id}/receipt`)}>
          Надходження
        </Link>
        <Link className="button" to={servicePath(`/storage/${item.id}/write-off`)}>
          Списання
        </Link>
        <Link to={servicePath(`/storage/${item.id}/edit`)}>Редагувати</Link>
        <button
          type="button"
          disabled={setArchived.isPending}
          onClick={() => setArchived.mutate(!item.archived)}
        >
          {item.archived ? 'Відновити' : 'Архівувати'}
        </button>
      </div>
      {item.archived && <p>Архівований товар не пропонується для продажу.</p>}
      {setArchived.isError && (
        <p role="alert" className="field-error">
          Не вдалося змінити статус. Спробуйте ще раз.
        </p>
      )}
      <h3>Історія рухів</h3>
      <History item={item} />
    </section>
  )
}

/** "2026-05-13T11:00:00+03:00" → "13.05.2026 11:00" (the API's time is in the organization's zone). */
const formatDateTime = (rfc3339: string) => `${formatDate(rfc3339)} ${rfc3339.slice(11, 16)}`

function costOf(m: Movement, unit: string) {
  if (!m.totalCost) return '—'
  const per = m.unitCost ? ` (${formatMoney(m.unitCost)} за ${unit})` : ''
  return `${formatMoney(m.totalCost)}${per}`
}

function reasonOf(m: Movement) {
  if (!m.reason) return ''
  return m.comment
    ? `${writeOffReasonLabel(m.reason)}: ${m.comment}`
    : writeOffReasonLabel(m.reason)
}

function History({ item }: { item: Item }) {
  const query = useMovements(item.id)
  return (
    <QueryView query={query}>
      {(moves) =>
        moves.length === 0 ? (
          <Empty>Рухів ще не було.</Empty>
        ) : (
          <TableScroll label="Історія рухів">
            <table aria-label="Історія рухів" className="data-table">
              <thead>
                <tr>
                  <th scope="col">Дата</th>
                  <th scope="col">Рух</th>
                  <th scope="col">Кількість</th>
                  <th scope="col">Вартість</th>
                  <th scope="col">Причина</th>
                </tr>
              </thead>
              <tbody>
                {moves.map((m) => (
                  <tr key={m.id}>
                    <td data-label="Дата">{formatDateTime(m.occurredAt)}</td>
                    <td data-label="Рух">{movementLabel(m.kind)}</td>
                    <td data-label="Кількість">
                      {formatQuantity(m.quantity, item.unit, { sign: true })}
                    </td>
                    <td data-label="Вартість">{costOf(m, item.unit)}</td>
                    <td data-label="Причина">{reasonOf(m)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </TableScroll>
        )
      }
    </QueryView>
  )
}

export function ItemNotFound() {
  return (
    <section className="section">
      <h2>Товар не знайдено</h2>
      <Link to={servicePath('/storage')}>До складу</Link>
    </section>
  )
}
