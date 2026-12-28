import { useState } from 'react'
import { Link, useParams } from 'react-router'
import { ApiError } from '../../../shared/api/client'
import { formatDate } from '../../../shared/format/date'
import { formatMoney } from '../../../shared/format/money'
import { QueryView } from '../../../shared/ui/QueryView'
import { MoneyCell } from '../../storage/ui/MoneyCell'
import type { Sale } from '../domain/sale'
import { Figures } from '../../../shared/ui/Figures'
import { formatSoldAt } from './format'
import { useCancelSale, useSale } from './queries'
import { servicePath } from '../../../shared/routes'

/** A sale's card: buyer, lines, discount, profit, and cancelling it. */
export function SalePage() {
  const { id = '' } = useParams()
  const query = useSale(id)
  if (query.error instanceof ApiError && query.error.status === 404) {
    return (
      <section className="section">
        <p>
          <Link to={servicePath('/sales')}>← Продажі</Link>
        </p>
        <p>Продаж не знайдено.</p>
      </section>
    )
  }
  return <QueryView query={query}>{(sale) => <SaleCard sale={sale} />}</QueryView>
}

function SaleCard({ sale }: { sale: Sale }) {
  const cancel = useCancelSale(sale.id)
  const [confirming, setConfirming] = useState(false)
  const discount =
    formatMoney(sale.discountAmount) +
    (sale.discount.kind === 'percent' ? ` (${sale.discount.percent} %)` : '')

  return (
    <section className="section">
      <p>
        <Link to={servicePath('/sales')}>← Продажі</Link>
      </p>
      <h2>Продаж {formatSoldAt(sale.soldAt)}</h2>
      <p>
        Покупець: <Link to={servicePath(`/people/${sale.person.id}`)}>{sale.person.fullName}</Link>
      </p>
      {sale.status === 'cancelled' && sale.cancelledAt && (
        <p className="badge">Скасовано {formatDate(sale.cancelledAt)}</p>
      )}

      <table aria-label="Позиції" className="data-table">
        <thead>
          <tr>
            <th scope="col">Товар</th>
            <th scope="col">Кількість</th>
            <th scope="col">Ціна</th>
            <th scope="col">Сума</th>
            <th scope="col">До сплати</th>
            <th scope="col">Собівартість</th>
            <th scope="col">Прибуток</th>
          </tr>
        </thead>
        <tbody>
          {sale.lines.map((l) => (
            <tr key={l.itemId}>
              <th scope="row">
                <Link to={servicePath(`/storage/${l.itemId}`)}>{l.itemName}</Link>
              </th>
              <td data-label="Кількість">{l.quantity}</td>
              <td data-label="Ціна">{formatMoney(l.unitPrice)}</td>
              <td data-label="Сума">{formatMoney(l.subtotal)}</td>
              <td data-label="До сплати">{formatMoney(l.final)}</td>
              <td data-label="Собівартість">{formatMoney(l.cost)}</td>
              <MoneyCell value={l.profit} label="Прибуток" />
            </tr>
          ))}
        </tbody>
      </table>

      <Figures
        label="Розрахунок"
        figures={[
          { label: 'Сума', value: formatMoney(sale.subtotal) },
          { label: 'Знижка', value: discount },
          { label: 'До сплати', value: formatMoney(sale.final) },
          { label: 'Собівартість', value: formatMoney(sale.cost) },
          { label: 'Прибуток', value: formatMoney(sale.profit), loss: sale.profit.amount < 0 },
        ]}
      />

      {sale.status === 'completed' &&
        (confirming ? (
          <div role="group" aria-label="Підтвердження" className="editor__confirm">
            <p>Скасувати цей продаж? Товари повернуться на склад.</p>
            <button
              type="button"
              className="danger"
              disabled={cancel.isPending}
              onClick={() => cancel.mutate(undefined, { onSettled: () => setConfirming(false) })}
            >
              Так, скасувати
            </button>
            <button type="button" onClick={() => setConfirming(false)}>
              Ні
            </button>
          </div>
        ) : (
          <button type="button" className="danger" onClick={() => setConfirming(true)}>
            Скасувати продаж
          </button>
        ))}
      {cancel.isError && (
        <p role="alert" className="field-error">
          Не вдалося скасувати. Спробуйте ще раз.
        </p>
      )}
    </section>
  )
}
