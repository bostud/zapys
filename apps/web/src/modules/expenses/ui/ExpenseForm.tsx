import { type FormEvent, useState } from 'react'
import { fieldErrorCodes } from '../../../shared/api/fieldErrors'
import { formatMoneyInput, parseMoneyInput } from '../../../shared/format/money'
import { Field } from '../../../shared/ui/Field'
import { type Expense, type ExpenseInput, PURPOSE_MAX_LENGTH } from '../domain/expense'

type Props = {
  /** The expense being changed; absent when adding one. */
  initial?: Expense
  /** Today in the organization's time zone: the default and the latest date. */
  today: string
  onSubmit: (input: ExpenseInput) => Promise<Expense>
  onSaved: () => void
}

/** User-facing messages for the API's expense field error codes. */
function fieldMessage(field: string, code: string | undefined): string | undefined {
  if (!code) return undefined
  switch (field) {
    case 'spentOn':
      return code === 'future' ? 'Дата не може бути в майбутньому' : 'Вкажіть дату'
    case 'amount':
      return code === 'not_positive' || code === 'negative'
        ? 'Сума має бути більшою за 0'
        : 'Вкажіть суму, наприклад 600 або 600,50'
    default:
      return code === 'too_long'
        ? `Не більше ${PURPOSE_MAX_LENGTH} символів`
        : 'Вкажіть, на що витрачено'
  }
}

export function ExpenseForm({ initial, today, onSubmit, onSaved }: Props) {
  const [spentOn, setSpentOn] = useState(initial?.spentOn ?? today)
  const [amount, setAmount] = useState(initial ? formatMoneyInput(initial.amount.amount) : '')
  const [purpose, setPurpose] = useState(initial?.purpose ?? '')
  const [errors, setErrors] = useState<Record<string, string>>({})
  const [failed, setFailed] = useState(false)
  const [busy, setBusy] = useState(false)

  const submit = (e: FormEvent) => {
    e.preventDefault()
    setFailed(false)
    const minor = parseMoneyInput(amount)
    if (minor === null) {
      setErrors({ amount: 'invalid' })
      return
    }
    setBusy(true)
    setErrors({})
    onSubmit({ spentOn, amount: minor, purpose }).then(onSaved, (err: unknown) => {
      setBusy(false)
      const fields = fieldErrorCodes(err)
      if (fields) setErrors(fields)
      else setFailed(true)
    })
  }
  const error = (field: string) => fieldMessage(field, errors[field])

  return (
    <form className="org-form" onSubmit={submit} noValidate>
      <Field
        id="expense-date"
        label="Дата"
        type="date"
        max={today}
        required
        value={spentOn}
        onChange={(e) => setSpentOn(e.target.value)}
        error={error('spentOn')}
      />
      <Field
        id="expense-amount"
        label="Сума"
        inputMode="decimal"
        autoComplete="off"
        placeholder="600,00"
        required
        autoFocus={!initial}
        value={amount}
        onChange={(e) => setAmount(e.target.value)}
        error={error('amount')}
      />
      <Field
        id="expense-purpose"
        label="На що"
        maxLength={PURPOSE_MAX_LENGTH}
        required
        value={purpose}
        onChange={(e) => setPurpose(e.target.value)}
        error={error('purpose')}
      />
      {failed && (
        <p role="alert" className="field-error">
          Не вдалося зберегти. Спробуйте ще раз.
        </p>
      )}
      <button type="submit" disabled={busy}>
        Зберегти
      </button>
    </form>
  )
}
