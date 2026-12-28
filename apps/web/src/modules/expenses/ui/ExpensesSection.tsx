import { type ReactNode, useState } from 'react'
import { Link, Route, Routes, useNavigate, useParams } from 'react-router'
import { ApiError } from '../../../shared/api/client'
import { servicePath } from '../../../shared/routes'
import { QueryView } from '../../../shared/ui/QueryView'
import { todayIn } from '../../calendar/application/time'
import type { Expense } from '../domain/expense'
import { ExpenseForm } from './ExpenseForm'
import { ExpensesPage } from './ExpensesPage'
import { useDeleteExpense, useExpense, useSaveExpense } from './queries'

type Props = {
  /** The organization's time zone. */
  tz: string
  /** For tests; defaults to the real clock. */
  now?: Date
}

const listPath = servicePath('/expenses')

/** The «Витрати» section: /expenses, /expenses/new and /expenses/:id. */
export function ExpensesSection({ tz, now }: Props) {
  const today = todayIn(tz, now)
  return (
    <Routes>
      <Route index element={<ExpensesPage />} />
      <Route path="new" element={<NewExpense today={today} />} />
      <Route path=":id" element={<ExistingExpense today={today} />} />
    </Routes>
  )
}

function Frame({ children }: { children: ReactNode }) {
  return (
    <section className="section">
      <p>
        <Link to={listPath}>← Витрати</Link>
      </p>
      {children}
    </section>
  )
}

function NewExpense({ today }: { today: string }) {
  const navigate = useNavigate()
  const save = useSaveExpense()
  return (
    <Frame>
      <h2>Нова витрата</h2>
      <ExpenseForm today={today} onSubmit={save.mutateAsync} onSaved={() => navigate(listPath)} />
    </Frame>
  )
}

function ExistingExpense({ today }: { today: string }) {
  const { id = '' } = useParams()
  const navigate = useNavigate()
  const query = useExpense(id)
  const save = useSaveExpense(id)
  if (query.error instanceof ApiError && query.error.status === 404) {
    return (
      <Frame>
        <p>Витрату не знайдено.</p>
      </Frame>
    )
  }
  return (
    <QueryView query={query}>
      {(expense) => (
        <Frame>
          <h2>Витрата</h2>
          <ExpenseForm
            key={expense.id}
            initial={expense}
            today={today}
            onSubmit={save.mutateAsync}
            onSaved={() => navigate(listPath)}
          />
          <DeleteExpense expense={expense} onDeleted={() => navigate(listPath)} />
        </Frame>
      )}
    </QueryView>
  )
}

function DeleteExpense({ expense, onDeleted }: { expense: Expense; onDeleted: () => void }) {
  const remove = useDeleteExpense(expense.id)
  const [confirming, setConfirming] = useState(false)
  return (
    <>
      {confirming ? (
        <div role="group" aria-label="Підтвердження" className="editor__confirm">
          <p>Видалити витрату «{expense.purpose}»?</p>
          <div className="actions">
            <button
              type="button"
              className="danger"
              disabled={remove.isPending}
              onClick={() =>
                remove.mutate(undefined, {
                  onSuccess: onDeleted,
                  onError: () => setConfirming(false),
                })
              }
            >
              Так, видалити
            </button>
            <button type="button" onClick={() => setConfirming(false)}>
              Ні
            </button>
          </div>
        </div>
      ) : (
        <div className="actions">
          <button type="button" className="danger" onClick={() => setConfirming(true)}>
            Видалити
          </button>
        </div>
      )}
      {remove.isError && (
        <p role="alert" className="field-error">
          Не вдалося видалити. Спробуйте ще раз.
        </p>
      )}
    </>
  )
}
