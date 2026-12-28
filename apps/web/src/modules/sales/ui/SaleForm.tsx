import { type FormEvent, useId, useState } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { ApiError } from '../../../shared/api/client'
import { fieldErrorCodes } from '../../../shared/api/fieldErrors'
import { formatMoney, formatMoneyInput, parseMoneyInput } from '../../../shared/format/money'
import { zonedInstant, zonedParts } from '../../calendar/application/time'
import type { PersonRef } from '../../people/domain/person'
import { PersonPicker } from '../../people/ui/PersonPicker'
import { formatQuantity, type ItemRow } from '../../storage/domain/item'
import { ItemPicker } from '../../storage/ui/ItemPicker'
import { storageKeys } from '../../storage/ui/queries'
import {
  applyDiscount,
  calculate,
  DISCOUNT_KINDS,
  DISCOUNT_LABELS,
  type Discount,
  type DiscountKind,
  discountInput,
  type Sale,
  type SaleInput,
  type ShortItem,
} from '../domain/sale'
import { Figures } from '../../../shared/ui/Figures'

type Line = { key: number; item: ItemRow | null; quantity: string; price: string }

type Props = {
  tz: string
  now?: Date
  onSubmit: (input: SaleInput) => Promise<Sale>
  onSaved: (sale: Sale) => void
}

const DISCOUNT_FIELDS: Record<Exclude<DiscountKind, 'none'>, string> = {
  percent: 'Відсоток знижки',
  amount: 'Сума знижки',
  final_price: 'Кінцева ціна',
}

const FIELD_MESSAGES: Record<string, string> = {
  required: 'Обов’язкове поле.',
  not_found: 'Не знайдено.',
  archived: 'В архіві.',
  future: 'Дата не може бути в майбутньому.',
  invalid: 'Невірне значення.',
  negative: 'Не може бути менше нуля.',
  duplicate: 'Цей товар уже є в іншому рядку.',
  too_large: 'Знижка більша за суму.',
}

const quantityOf = (l: Line) => (/^\d+$/.test(l.quantity) ? Number(l.quantity) : null)

/** A whole percent or an amount as typed; null when it is not a number. */
function discountOf(kind: DiscountKind, text: string): Discount {
  const d: Discount = { kind, percent: null, amount: null, finalPrice: null }
  const t = text.trim()
  if (kind === 'percent') d.percent = /^\d+$/.test(t) ? Number(t) : t ? NaN : null
  if (kind === 'amount') d.amount = parseMoneyInput(t) ?? (t ? NaN : null)
  if (kind === 'final_price') d.finalPrice = parseMoneyInput(t) ?? (t ? NaN : null)
  return d
}

/** A new sale: buyer, date, lines, discount, with live figures (sales spec). */
export function SaleForm({ tz, now, onSubmit, onSaved }: Props) {
  const id = useId()
  const client = useQueryClient()
  const start = zonedParts(now ?? new Date(), tz)
  const [buyer, setBuyer] = useState<PersonRef | null>(null)
  const [date, setDate] = useState(start.date)
  const [time, setTime] = useState(start.time)
  const [dateTouched, setDateTouched] = useState(false)
  const [lines, setLines] = useState<Line[]>([{ key: 1, item: null, quantity: '1', price: '' }])
  const [nextKey, setNextKey] = useState(2)
  const [kind, setKind] = useState<DiscountKind>('none')
  const [discountText, setDiscountText] = useState('')
  const [errors, setErrors] = useState<Record<string, string>>({})
  const [short, setShort] = useState<Record<string, number>>({})
  const [failure, setFailure] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  const update = (key: number, patch: Partial<Line>) =>
    setLines((ls) => ls.map((l) => (l.key === key ? { ...l, ...patch } : l)))

  const priced = lines.map((l) => ({
    quantity: quantityOf(l) ?? 0,
    unitPrice: parseMoneyInput(l.price) ?? 0,
    unitCost: l.item?.buyPrice.amount ?? 0,
  }))
  const discount = discountOf(kind, discountText)
  const figures = calculate(priced, discount)
  const discountInvalid = kind !== 'none' && discountText.trim() !== '' && !figures.discountValid
  const discountMessage = discountInvalid
    ? (discount.amount ?? discount.finalPrice ?? 0) > figures.subtotal
      ? FIELD_MESSAGES.too_large
      : FIELD_MESSAGES.invalid
    : errors.discount
  const currency = lines.find((l) => l.item)?.item?.sellPrice.currency ?? 'UAH'
  const money = (amount: number) => formatMoney({ amount, currency })

  /** What there is of a line's item, when the line wants more. */
  const shortOf = (l: Line): number | null => {
    if (!l.item) return null
    const available = short[l.item.id] ?? l.item.quantity
    const q = quantityOf(l)
    return q !== null && q > available ? available : null
  }

  function validate(): Record<string, string> {
    const out: Record<string, string> = {}
    if (!buyer) out.personId = 'Виберіть покупця.'
    lines.forEach((l, i) => {
      if (!l.item) out[`lines[${i}].itemId`] = 'Виберіть товар.'
      if (!quantityOf(l)) out[`lines[${i}].quantity`] = 'Вкажіть кількість, більшу за нуль.'
      if (parseMoneyInput(l.price) === null) out[`lines[${i}].unitPrice`] = 'Вкажіть ціну.'
    })
    if (kind !== 'none' && applyDiscount(figures.subtotal, discount) === null)
      out.discount = discountText.trim()
        ? (discountMessage ?? FIELD_MESSAGES.invalid!)
        : 'Вкажіть знижку.'
    return out
  }

  async function submit(e: FormEvent) {
    e.preventDefault()
    setFailure(null)
    const found = validate()
    setErrors(found)
    if (Object.keys(found).length > 0 || lines.some((l) => shortOf(l) !== null)) return
    const input: SaleInput = {
      personId: buyer!.id,
      ...(dateTouched ? { soldAt: zonedInstant(date, time, tz) } : {}),
      lines: lines.map((l) => ({
        itemId: l.item!.id,
        quantity: quantityOf(l)!,
        unitPrice: parseMoneyInput(l.price)!,
      })),
      discount: discountInput(discount),
    }
    setBusy(true)
    try {
      onSaved(await onSubmit(input))
    } catch (err) {
      const codes = fieldErrorCodes(err)
      if (codes) {
        setErrors(
          Object.fromEntries(
            Object.entries(codes).map(([f, c]) => [
              f,
              FIELD_MESSAGES[c] ?? FIELD_MESSAGES.invalid!,
            ]),
          ),
        )
      } else if (err instanceof ApiError && err.code === 'insufficient_stock') {
        const items = (err.details.items ?? []) as ShortItem[]
        setShort(Object.fromEntries(items.map((it) => [it.itemId, it.available])))
        setFailure('Недостатньо товару на складі. Зменште кількість у позначених рядках.')
        void client.invalidateQueries({ queryKey: storageKeys.all })
      } else {
        setFailure('Не вдалося оформити продаж. Спробуйте ще раз.')
      }
    } finally {
      setBusy(false)
    }
  }

  const fieldError = (fieldId: string, message: string | undefined) =>
    message && (
      <p id={`${fieldId}-error`} className="field-error">
        {message}
      </p>
    )
  const invalidProps = (fieldId: string, message: string | undefined | false | null) => ({
    id: fieldId,
    'aria-invalid': message ? true : undefined,
    'aria-describedby': message ? `${fieldId}-error` : undefined,
  })

  return (
    <form aria-label="Продаж" className="org-form sale-form" onSubmit={submit} noValidate>
      <div className="field">
        <PersonPicker label="Покупець" value={buyer} onChange={setBuyer} />
        {errors.personId && <p className="field-error">{errors.personId}</p>}
      </div>
      <div className="field-row">
        <div className="field">
          <label htmlFor={`${id}-date`}>Дата</label>
          <input
            {...invalidProps(`${id}-date`, errors.soldAt)}
            type="date"
            value={date}
            onChange={(e) => {
              setDate(e.target.value)
              setDateTouched(true)
            }}
          />
        </div>
        <div className="field">
          <label htmlFor={`${id}-time`}>Час</label>
          <input
            id={`${id}-time`}
            type="time"
            value={time}
            onChange={(e) => {
              setTime(e.target.value)
              setDateTouched(true)
            }}
          />
        </div>
        {fieldError(`${id}-date`, errors.soldAt)}
      </div>

      {errors.lines && <p className="field-error">{errors.lines}</p>}
      {lines.map((l, i) => {
        const lineId = `${id}-line-${l.key}`
        const available = shortOf(l)
        const qtyMessage =
          available !== null && l.item
            ? `На складі лише ${formatQuantity(available, l.item.unit)}.`
            : errors[`lines[${i}].quantity`]
        const itemMessage = errors[`lines[${i}].itemId`]
        const priceMessage = errors[`lines[${i}].unitPrice`]
        return (
          <fieldset key={l.key} className="sale-line">
            <legend>Рядок {i + 1}</legend>
            <div className="field">
              <ItemPicker
                value={l.item?.id ?? null}
                invalid={Boolean(itemMessage)}
                describedBy={itemMessage ? `${lineId}-item-error` : undefined}
                onChange={(item) =>
                  update(l.key, { item, price: formatMoneyInput(item.sellPrice.amount) })
                }
              />
              {fieldError(`${lineId}-item`, itemMessage)}
            </div>
            <div className="field">
              <label htmlFor={`${lineId}-qty`}>Кількість</label>
              <input
                {...invalidProps(`${lineId}-qty`, qtyMessage)}
                type="number"
                min={1}
                step={1}
                inputMode="numeric"
                value={l.quantity}
                onChange={(e) => update(l.key, { quantity: e.target.value })}
              />
              {fieldError(`${lineId}-qty`, qtyMessage)}
            </div>
            <div className="field">
              <label htmlFor={`${lineId}-price`}>Ціна за одиницю</label>
              <input
                {...invalidProps(`${lineId}-price`, priceMessage)}
                inputMode="decimal"
                value={l.price}
                onChange={(e) => update(l.key, { price: e.target.value })}
              />
              {fieldError(`${lineId}-price`, priceMessage)}
            </div>
            {lines.length > 1 && (
              <button
                type="button"
                onClick={() => setLines((ls) => ls.filter((x) => x.key !== l.key))}
              >
                Прибрати рядок
              </button>
            )}
          </fieldset>
        )
      })}
      <p>
        <button
          type="button"
          onClick={() => {
            setLines((ls) => [...ls, { key: nextKey, item: null, quantity: '1', price: '' }])
            setNextKey((k) => k + 1)
          }}
        >
          Додати товар
        </button>
      </p>

      <fieldset className="choice">
        <legend>Знижка</legend>
        {DISCOUNT_KINDS.map((k) => (
          <label key={k}>
            <input
              type="radio"
              name={`${id}-discount`}
              value={k}
              checked={kind === k}
              onChange={() => {
                setKind(k)
                setDiscountText('')
              }}
            />
            {DISCOUNT_LABELS[k]}
          </label>
        ))}
        {kind !== 'none' && (
          <div className="field">
            <label htmlFor={`${id}-discount-value`}>{DISCOUNT_FIELDS[kind]}</label>
            <input
              {...invalidProps(`${id}-discount-value`, discountMessage)}
              inputMode={kind === 'percent' ? 'numeric' : 'decimal'}
              value={discountText}
              onChange={(e) => setDiscountText(e.target.value)}
            />
            {fieldError(`${id}-discount-value`, discountMessage)}
          </div>
        )}
      </fieldset>

      <Figures
        label="Розрахунок"
        figures={[
          { label: 'Сума', value: money(figures.subtotal) },
          { label: 'Знижка', value: money(figures.discount) },
          { label: 'До сплати', value: money(figures.final) },
          { label: 'Собівартість', value: money(figures.cost) },
          { label: 'Прибуток', value: money(figures.profit), loss: figures.profit < 0 },
        ]}
      />

      {failure && (
        <p role="alert" className="field-error">
          {failure}
        </p>
      )}
      <button type="submit" disabled={busy}>
        Оформити продаж
      </button>
    </form>
  )
}
