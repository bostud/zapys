import { useId } from 'react'
import { formatMoney } from '../../../shared/format/money'
import { formatQuantity, type ItemRow } from '../domain/item'
import { useStorageList } from './queries'

type Props = {
  /** The selected item id, or null. */
  value: string | null
  onChange: (item: ItemRow) => void
  label?: string
  invalid?: boolean
  describedBy?: string
}

/** A select of active items in stock, with their sell price and stock (for sales). */
export function ItemPicker({ value, onChange, label = 'Товар', invalid, describedBy }: Props) {
  const id = useId()
  const query = useStorageList({ filter: 'in_stock' })
  const items = query.data?.items ?? []

  return (
    <>
      <label htmlFor={id}>{label}</label>
      <select
        id={id}
        value={value ?? ''}
        disabled={query.isPending}
        aria-invalid={invalid || undefined}
        aria-describedby={describedBy}
        onChange={(e) => {
          const picked = items.find((it) => it.id === e.target.value)
          if (picked) onChange(picked)
        }}
      >
        <option value="" disabled>
          {query.isPending ? 'Завантаження…' : 'Виберіть товар'}
        </option>
        {items.map((it) => (
          <option key={it.id} value={it.id}>
            {it.name} · {formatMoney(it.sellPrice)} · {formatQuantity(it.quantity, it.unit)}
          </option>
        ))}
      </select>
    </>
  )
}
