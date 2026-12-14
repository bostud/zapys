import { type FormEvent, useState } from 'react'
import { Link } from 'react-router'
import { ApiError } from '../../../shared/api/client'
import { fieldErrorCodes } from '../../../shared/api/fieldErrors'
import { formatMoneyInput, parseMoneyInput } from '../../../shared/format/money'
import {
  DEFAULT_UNIT,
  type Item,
  type ItemInput,
  NAME_MAX_LENGTH,
  UNIT_MAX_LENGTH,
} from '../domain/item'
import { useFieldErrors } from './useFieldErrors'
import { servicePath } from '../../../shared/routes'

type Props = {
  /** The item being edited; absent when adding one (then with a quantity). */
  initial?: Item
  onSubmit: (input: ItemInput) => Promise<Item>
  onSaved: (item: Item) => void
}

export function ItemForm({ initial, onSubmit, onSaved }: Props) {
  const [name, setName] = useState(initial?.name ?? '')
  const [unit, setUnit] = useState(initial?.unit ?? DEFAULT_UNIT)
  const [quantity, setQuantity] = useState('')
  const [buy, setBuy] = useState(initial ? formatMoneyInput(initial.buyPrice.amount) : '')
  const [sell, setSell] = useState(initial ? formatMoneyInput(initial.sellPrice.amount) : '')
  const [existing, setExisting] = useState<string | null>(null)
  const [failed, setFailed] = useState(false)
  const [busy, setBusy] = useState(false)
  const { setErrors, field, error } = useFieldErrors()

  const submit = (e: FormEvent) => {
    e.preventDefault()
    const buyPrice = parseMoneyInput(buy)
    const sellPrice = parseMoneyInput(sell)
    const qty = quantity.trim() === '' ? 0 : Number(quantity)
    const bad: Record<string, string> = {}
    if (buyPrice === null) bad.buyPrice = 'invalid'
    if (sellPrice === null) bad.sellPrice = 'invalid'
    if (!initial && !(Number.isInteger(qty) && qty >= 0)) bad.quantity = 'invalid'
    setErrors(bad)
    if (Object.keys(bad).length > 0) return

    const input: ItemInput = { name, unit, buyPrice: buyPrice!, sellPrice: sellPrice! }
    if (!initial) input.quantity = qty
    setBusy(true)
    setFailed(false)
    setExisting(null)
    onSubmit(input).then(onSaved, (err: unknown) => {
      setBusy(false)
      const fields = fieldErrorCodes(err)
      if (fields) setErrors(fields)
      else if (err instanceof ApiError && err.code === 'item_name_taken')
        setExisting(typeof err.details.id === 'string' ? err.details.id : '')
      else setFailed(true)
    })
  }

  return (
    <form className="org-form" onSubmit={submit} noValidate>
      <label htmlFor="item-name">Назва</label>
      <input
        value={name}
        onChange={(e) => setName(e.target.value)}
        maxLength={NAME_MAX_LENGTH}
        required
        autoFocus={!initial}
        {...field('item-name', 'name')}
      />
      {error('item-name', 'name')}
      {existing !== null && (
        <p role="alert" className="field-error">
          Такий товар уже є.{' '}
          {existing && (
            <Link to={servicePath(`/storage/${existing}/receipt`)}>Оформити надходження</Link>
          )}
        </p>
      )}

      <label htmlFor="item-unit">Одиниця</label>
      <input
        value={unit}
        onChange={(e) => setUnit(e.target.value)}
        maxLength={UNIT_MAX_LENGTH}
        autoComplete="off"
        {...field('item-unit', 'unit')}
      />
      {error('item-unit', 'unit')}

      {!initial && (
        <>
          <label htmlFor="item-quantity">Кількість</label>
          <input
            inputMode="numeric"
            autoComplete="off"
            placeholder="0"
            value={quantity}
            onChange={(e) => setQuantity(e.target.value)}
            {...field('item-quantity', 'quantity')}
          />
          {error('item-quantity', 'quantity')}
        </>
      )}

      <label htmlFor="item-buy">Ціна закупівлі</label>
      <input
        inputMode="decimal"
        autoComplete="off"
        placeholder="120,00"
        value={buy}
        onChange={(e) => setBuy(e.target.value)}
        {...field('item-buy', 'buyPrice')}
      />
      {error('item-buy', 'buyPrice')}

      <label htmlFor="item-sell">Ціна продажу</label>
      <input
        inputMode="decimal"
        autoComplete="off"
        placeholder="200,00"
        value={sell}
        onChange={(e) => setSell(e.target.value)}
        {...field('item-sell', 'sellPrice')}
      />
      {error('item-sell', 'sellPrice')}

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
