import { formatMoney, type Money } from '../../../shared/format/money'

/** A money table cell; a negative amount is marked as a loss. */
export function MoneyCell({ value, label }: { value: Money; label: string }) {
  return (
    <td data-label={label} className={value.amount < 0 ? 'is-loss' : undefined}>
      {formatMoney(value)}
    </td>
  )
}
