import { Link, useSearchParams } from 'react-router'
import { formatMoney } from '../../../shared/format/money'
import { useAddressDraft } from '../../../shared/hooks/useAddressDraft'
import { pageParam, withPage } from '../../../shared/pageParam'
import { servicePath } from '../../../shared/routes'
import { Field } from '../../../shared/ui/Field'
import { Figures } from '../../../shared/ui/Figures'
import { Pagination } from '../../../shared/ui/Pagination'
import { QueryView } from '../../../shared/ui/QueryView'
import { Empty, Loading } from '../../../shared/ui/states'
import {
  type ExpenseFilters,
  filterErrors,
  filterParams,
  isFiltered,
  NO_FILTERS,
  readFilters,
  toQuery,
} from '../application/filters'
import { ExpensesTable } from './ExpensesTable'
import { useExpensesList } from './queries'

const hasErrors = (f: ExpenseFilters) => Object.keys(filterErrors(f)).length > 0

/** «Витрати»: the expenses matching the filters, latest first, with their total. */
export function ExpensesPage() {
  const [params, setParams] = useSearchParams()
  const applied = readFilters(params)
  // A changed filter starts from the first page: `page` is not carried over.
  const { draft, edit, apply } = useAddressDraft(applied, (next, options) =>
    setParams(filterParams(next), options),
  )
  const errors = filterErrors(draft)
  const query = useExpensesList(toQuery(applied, pageParam(params, 'page')), {
    enabled: !hasErrors(applied),
  })
  const field = (key: keyof ExpenseFilters) => ({
    id: `expenses-${key}`,
    value: draft[key],
    onChange: (e: { target: { value: string } }) => edit({ ...draft, [key]: e.target.value }),
    error: errors[key],
  })
  const amount = { inputMode: 'decimal', autoComplete: 'off' } as const

  return (
    <section className="section">
      <div className="section__toolbar">
        <h2>Витрати</h2>
        <Link className="button" to={servicePath('/expenses/new')}>
          Додати витрату
        </Link>
      </div>
      <div className="field-grid" role="group" aria-label="Фільтри">
        <Field label="Дата від" type="date" {...field('from')} />
        <Field label="Дата до" type="date" {...field('to')} />
        <Field label="Сума від" {...amount} {...field('min')} />
        <Field label="Сума до" {...amount} {...field('max')} />
        <Field label="На що" type="search" autoComplete="off" {...field('q')} />
        {isFiltered(draft) && (
          <button type="button" onClick={() => apply(NO_FILTERS)}>
            Скинути фільтри
          </button>
        )}
      </div>
      {!hasErrors(draft) && (
        <QueryView query={query}>
          {(list) => (
            <div className={query.isPlaceholderData ? 'is-refreshing' : undefined}>
              <Figures
                label="Підсумок"
                figures={[
                  { label: 'Витрат', value: list.total },
                  { label: 'На суму', value: formatMoney(list.totalAmount) },
                ]}
              />
              {list.total === 0 ? (
                <Empty>
                  {isFiltered(applied)
                    ? 'За цими умовами витрат немає.'
                    : 'Ще немає жодної витрати.'}
                </Empty>
              ) : list.items.length === 0 ? (
                // Past the last page: Pagination is on its way to it.
                <Loading />
              ) : (
                <ExpensesTable label="Витрати" items={list.items} />
              )}
              <Pagination
                label="Сторінки витрат"
                page={list.page}
                pageSize={list.pageSize}
                total={list.total}
                onSelect={(page, options) =>
                  setParams((prev) => withPage(prev, 'page', page), options)
                }
              />
            </div>
          )}
        </QueryView>
      )}
    </section>
  )
}
