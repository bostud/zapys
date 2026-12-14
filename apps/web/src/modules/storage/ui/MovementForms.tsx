import { type FormEvent, type ReactNode, useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router'
import { ApiError } from '../../../shared/api/client'
import { fieldErrorCodes } from '../../../shared/api/fieldErrors'
import { formatMoney, parseMoneyInput } from '../../../shared/format/money'
import { QueryView } from '../../../shared/ui/QueryView'
import {
  COMMENT_MAX_LENGTH,
  formatQuantity,
  type Item,
  type ReceiptInput,
  unitCostOf,
  WRITE_OFF_REASONS,
  type WriteOffInput,
  type WriteOffReason,
  writeOffReasonLabel,
} from '../domain/item'
import { ItemNotFound } from './ItemPage'
import { useItem, useReceive, useWriteOff } from './queries'
import { useFieldErrors } from './useFieldErrors'
import { servicePath } from '../../../shared/routes'

/** A whole number above zero, or null. */
function parseQuantity(text: string): number | null {
  const n = Number(text.trim())
  return text.trim() !== '' && Number.isInteger(n) && n > 0 ? n : null
}

/** Loads the item of the address and renders a movement form page for it. */
function ForItem({ title, children }: { title: string; children: (item: Item) => ReactNode }) {
  const { id = '' } = useParams()
  const query = useItem(id)
  if (query.error instanceof ApiError && query.error.status === 404) return <ItemNotFound />
  return (
    <QueryView query={query}>
      {(item) => (
        <section className="section">
          <p>
            <Link to={servicePath(`/storage/${item.id}`)}>← {item.name}</Link>
          </p>
          <h2>
            {title}: {item.name}
          </h2>
          <p>Зараз на складі: {formatQuantity(item.quantity, item.unit)}</p>
          {children(item)}
        </section>
      )}
    </QueryView>
  )
}

export function ReceiptPage() {
  return <ForItem title="Надходження">{(item) => <ReceiptForm item={item} />}</ForItem>
}

export function WriteOffPage() {
  return <ForItem title="Списання">{(item) => <WriteOffForm item={item} />}</ForItem>
}

type CostMode = 'unit' | 'total'

/** A receipt: quantity and an optional cost, per unit or for the whole quantity. */
function ReceiptForm({ item }: { item: Item }) {
  const navigate = useNavigate()
  const receive = useReceive(item.id)
  const [quantity, setQuantity] = useState('')
  const [mode, setMode] = useState<CostMode>('unit')
  const [cost, setCost] = useState('')
  const [failed, setFailed] = useState(false)
  const { setErrors, field, error } = useFieldErrors()

  const qty = parseQuantity(quantity)
  const amount = cost.trim() === '' ? null : parseMoneyInput(cost)
  const costKey = mode === 'unit' ? 'unitCost' : 'totalCost'
  let summary = 'Ціна закупівлі не зміниться'
  if (amount !== null && qty !== null) {
    summary =
      mode === 'total'
        ? `За одиницю: ${formatMoney({ amount: unitCostOf(amount, qty)!, currency: item.buyPrice.currency })}`
        : `Загалом: ${formatMoney({ amount: amount * qty, currency: item.buyPrice.currency })}`
  } else if (cost.trim() !== '') summary = ''

  const submit = (e: FormEvent) => {
    e.preventDefault()
    const bad: Record<string, string> = {}
    if (qty === null) bad.quantity = 'invalid'
    if (cost.trim() !== '' && amount === null) bad[costKey] = 'invalid'
    setErrors(bad)
    if (Object.keys(bad).length > 0) return
    const input: ReceiptInput = { quantity: qty! }
    if (amount !== null) input[costKey] = amount
    setFailed(false)
    receive.mutateAsync(input).then(
      () => navigate(servicePath(`/storage/${item.id}`)),
      (err: unknown) => {
        const fields = fieldErrorCodes(err)
        if (fields) setErrors(fields)
        else setFailed(true)
      },
    )
  }

  return (
    <form className="org-form" aria-label="Надходження" onSubmit={submit} noValidate>
      <label htmlFor="receipt-quantity">Кількість</label>
      <input
        inputMode="numeric"
        autoComplete="off"
        autoFocus
        value={quantity}
        onChange={(e) => setQuantity(e.target.value)}
        {...field('receipt-quantity', 'quantity')}
      />
      {error('receipt-quantity', 'quantity')}

      <fieldset className="choice">
        <legend>Вартість вказано</legend>
        {(['unit', 'total'] as const).map((m) => (
          <label key={m}>
            <input
              type="radio"
              name="receipt-mode"
              value={m}
              checked={mode === m}
              onChange={() => setMode(m)}
            />
            {m === 'unit' ? 'за одиницю' : 'загалом'}
          </label>
        ))}
      </fieldset>

      <label htmlFor="receipt-cost">Вартість</label>
      <input
        inputMode="decimal"
        autoComplete="off"
        placeholder="необов'язково"
        value={cost}
        onChange={(e) => setCost(e.target.value)}
        {...field('receipt-cost', costKey)}
      />
      {error('receipt-cost', costKey)}
      <p role="status" className="hint">
        {summary}
      </p>

      {failed && (
        <p role="alert" className="field-error">
          Не вдалося зберегти. Спробуйте ще раз.
        </p>
      )}
      <button type="submit" disabled={receive.isPending}>
        Оформити
      </button>
    </form>
  )
}

/** A write-off: quantity and a reason; «інше» needs a comment. */
function WriteOffForm({ item }: { item: Item }) {
  const navigate = useNavigate()
  const writeOff = useWriteOff(item.id)
  const [quantity, setQuantity] = useState('')
  const [reason, setReason] = useState<WriteOffReason>('defect')
  const [comment, setComment] = useState('')
  const [alert, setAlert] = useState<string | null>(null)
  const { setErrors, field, error } = useFieldErrors()

  const submit = (e: FormEvent) => {
    e.preventDefault()
    const qty = parseQuantity(quantity)
    if (qty === null) {
      setErrors({ quantity: 'invalid' })
      return
    }
    setErrors({})
    setAlert(null)
    const input: WriteOffInput = { quantity: qty, reason }
    if (comment.trim()) input.comment = comment.trim()
    writeOff.mutateAsync(input).then(
      () => navigate(servicePath(`/storage/${item.id}`)),
      (err: unknown) => {
        const fields = fieldErrorCodes(err)
        if (fields) setErrors(fields)
        else if (err instanceof ApiError && err.code === 'insufficient_stock')
          setAlert(`На складі лише ${formatQuantity(item.quantity, item.unit)}.`)
        else setAlert('Не вдалося зберегти. Спробуйте ще раз.')
      },
    )
  }

  return (
    <form className="org-form" onSubmit={submit} noValidate>
      <label htmlFor="write-off-quantity">Кількість</label>
      <input
        inputMode="numeric"
        autoComplete="off"
        autoFocus
        value={quantity}
        onChange={(e) => setQuantity(e.target.value)}
        {...field('write-off-quantity', 'quantity')}
      />
      {error('write-off-quantity', 'quantity')}

      <label htmlFor="write-off-reason">Причина</label>
      <select
        value={reason}
        onChange={(e) => setReason(e.target.value as WriteOffReason)}
        {...field('write-off-reason', 'reason')}
      >
        {WRITE_OFF_REASONS.map((r) => (
          <option key={r} value={r}>
            {writeOffReasonLabel(r)}
          </option>
        ))}
      </select>
      {error('write-off-reason', 'reason')}

      <label htmlFor="write-off-comment">Коментар</label>
      <textarea
        rows={2}
        maxLength={COMMENT_MAX_LENGTH}
        value={comment}
        onChange={(e) => setComment(e.target.value)}
        {...field('write-off-comment', 'comment')}
      />
      {error('write-off-comment', 'comment')}

      {alert && (
        <p role="alert" className="field-error">
          {alert}
        </p>
      )}
      <button type="submit" disabled={writeOff.isPending}>
        Списати
      </button>
    </form>
  )
}
