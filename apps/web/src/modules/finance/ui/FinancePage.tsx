import type { UseQueryResult } from '@tanstack/react-query'
import type { ReactNode } from 'react'
import { Link, useSearchParams } from 'react-router'
import { formatDate, isIsoDate } from '../../../shared/format/date'
import { formatMoney } from '../../../shared/format/money'
import { useAddressDraft } from '../../../shared/hooks/useAddressDraft'
import { pageParam, withPage } from '../../../shared/pageParam'
import { containing } from '../../../shared/period/period'
import { servicePath } from '../../../shared/routes'
import { Figures } from '../../../shared/ui/Figures'
import { Pagination } from '../../../shared/ui/Pagination'
import { QueryView } from '../../../shared/ui/QueryView'
import { Empty, Loading } from '../../../shared/ui/states'
import { TableScroll } from '../../../shared/ui/TableScroll'
import { todayIn } from '../../calendar/application/time'
import { ExpensesTable } from '../../expenses/ui/ExpensesTable'
import { useExpensesList } from '../../expenses/ui/queries'
import { isValidRange, rangeOf } from '../application/range'
import type { DateRange, IncomeOperation } from '../domain/finance'
import { FinanceChart } from './FinanceChart'
import { ALWAYS_FRESH, useFinanceSummary, useIncome } from './queries'
import { RangePicker } from './RangePicker'

type Props = {
  /** The organization's time zone. */
  tz: string
  /** For tests; defaults to the real clock. */
  now?: Date
}

/**
 * «Фінанси»: income and expenses of a range of dates as a histogram, their
 * totals, then the operations they consist of. The three parts load, fail and
 * retry on their own.
 */
export function FinancePage({ tz, now = new Date() }: Props) {
  const [params, setParams] = useSearchParams()
  const month = rangeOf(containing('month', now, tz))
  const date = (key: keyof DateRange) => {
    const text = params.get(key) ?? ''
    return isIsoDate(text) ? text : month[key]
  }
  const range: DateRange = { from: date('from'), to: date('to') }
  // Another range starts both lists from the first page: only it is written.
  const { draft, edit, apply } = useAddressDraft(range, (next, options) => {
    if (isValidRange(next)) setParams(next, options)
  })
  const shown = isValidRange(range)

  const summary = useFinanceSummary(range, shown)
  const income = useIncome(range, pageParam(params, 'incomePage'), shown)
  const expenses = useExpensesList(
    { ...range, page: pageParam(params, 'expensePage') },
    { enabled: shown, ...ALWAYS_FRESH },
  )
  const selectPage = (key: string) => (page: number, options?: { replace: boolean }) =>
    setParams((prev) => withPage(prev, key, page), options)

  return (
    <section className="section finance">
      <h2>Фінанси</h2>
      <RangePicker
        range={draft}
        today={todayIn(tz, now)}
        now={now}
        tz={tz}
        onEdit={edit}
        onSelect={apply}
      />
      {shown && isValidRange(draft) && (
        <>
          <Part query={summary}>
            {(s) => (
              <>
                {s.totals.income.amount === 0 && s.totals.expense.amount === 0 ? (
                  <Empty>За цей проміжок операцій немає.</Empty>
                ) : (
                  <FinanceChart key={`${s.from} ${s.to}`} summary={s} />
                )}
                <Figures
                  label="Підсумок"
                  figures={[
                    { label: 'Загальний дохід', value: formatMoney(s.totals.income) },
                    { label: 'Загальні витрати', value: formatMoney(s.totals.expense) },
                  ]}
                />
              </>
            )}
          </Part>
          <Operations
            title="Дохідні операції"
            empty="Дохідних операцій немає."
            pages="Сторінки дохідних операцій"
            query={income}
            onSelectPage={selectPage('incomePage')}
          >
            {(items) => <IncomeTable items={items} />}
          </Operations>
          <Operations
            title="Витратні операції"
            empty="Витратних операцій немає."
            pages="Сторінки витратних операцій"
            query={expenses}
            onSelectPage={selectPage('expensePage')}
          >
            {(items) => <ExpensesTable label="Витратні операції" items={items} />}
          </Operations>
        </>
      )}
    </section>
  )
}

/** A query's data, dimmed while it still belongs to the previous choice. */
function Part<T>({ query, children }: { query: UseQueryResult<T>; children: (d: T) => ReactNode }) {
  return (
    <div className={query.isPlaceholderData ? 'is-refreshing' : undefined}>
      <QueryView query={query}>{children}</QueryView>
    </div>
  )
}

type Paged<T> = { items: T[]; total: number; page: number; pageSize: number }

function Operations<T>({
  title,
  empty,
  pages,
  query,
  onSelectPage,
  children,
}: {
  title: string
  empty: string
  /** Names the page buttons for screen readers. */
  pages: string
  query: UseQueryResult<Paged<T>>
  onSelectPage: (page: number, options?: { replace: boolean }) => void
  children: (items: T[]) => ReactNode
}) {
  return (
    <section aria-label={title} className="finance__operations">
      <h3>{title}</h3>
      <Part query={query}>
        {(list) => (
          <>
            {list.total === 0 ? (
              <Empty>{empty}</Empty>
            ) : list.items.length === 0 ? (
              // Past the last page: Pagination is on its way to it.
              <Loading />
            ) : (
              children(list.items)
            )}
            <Pagination
              label={pages}
              page={list.page}
              pageSize={list.pageSize}
              total={list.total}
              onSelect={onSelectPage}
            />
          </>
        )}
      </Part>
    </section>
  )
}

const source = (o: IncomeOperation) =>
  o.kind === 'sale' ? `/sales/${o.id}` : `/calendar?view=day&date=${o.at.slice(0, 10)}`

function IncomeTable({ items }: { items: IncomeOperation[] }) {
  return (
    <TableScroll label="Дохідні операції">
      <table aria-label="Дохідні операції" className="data-table operations">
        <thead>
          <tr>
            <th scope="col">Дата</th>
            <th scope="col">Вид</th>
            <th scope="col">Людина</th>
            <th scope="col">Послуга</th>
            <th scope="col">Сума</th>
          </tr>
        </thead>
        <tbody>
          {items.map((o) => (
            <tr key={`${o.kind} ${o.id}`}>
              <th scope="row">
                <Link to={servicePath(source(o))}>
                  {formatDate(o.at)} {o.at.slice(11, 16)}
                </Link>
              </th>
              <td data-label="Вид">{o.kind === 'sale' ? 'Продаж' : 'Візит'}</td>
              <td data-label="Людина">{o.personName}</td>
              <td data-label="Послуга">{o.serviceName}</td>
              <td data-label="Сума">{formatMoney(o.amount)}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </TableScroll>
  )
}
