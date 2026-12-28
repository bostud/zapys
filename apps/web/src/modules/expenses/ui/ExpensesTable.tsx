import { Link } from 'react-router'
import { formatDate } from '../../../shared/format/date'
import { formatMoney } from '../../../shared/format/money'
import { servicePath } from '../../../shared/routes'
import { TableScroll } from '../../../shared/ui/TableScroll'
import type { Expense } from '../domain/expense'

/** Expenses as rows leading to their pages; also used by «Фінанси». */
export function ExpensesTable({ label, items }: { label: string; items: Expense[] }) {
  return (
    <TableScroll label={label}>
      <table aria-label={label} className="data-table operations">
        <thead>
          <tr>
            <th scope="col">Дата</th>
            <th scope="col">На що</th>
            <th scope="col">Сума</th>
          </tr>
        </thead>
        <tbody>
          {items.map((e) => (
            <tr key={e.id}>
              <th scope="row">
                <Link to={servicePath(`/expenses/${e.id}`)}>{formatDate(e.spentOn)}</Link>
              </th>
              <td data-label="На що">{e.purpose}</td>
              <td data-label="Сума">{formatMoney(e.amount)}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </TableScroll>
  )
}
