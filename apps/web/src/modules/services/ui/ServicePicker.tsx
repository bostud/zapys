import { useId } from 'react'
import { formatMoney } from '../../../shared/format/money'
import { formatDuration, type Service } from '../domain/service'
import { useServicesList } from './queries'

type Props = {
  /** The selected service id, or null. */
  value: string | null
  onChange: (service: Service) => void
  /** The record's current service, shown even when it is no longer active. */
  current?: { id: string; name: string }
  label?: string
  invalid?: boolean
  describedBy?: string
}

/** A select of active services with their price and duration (for the calendar). */
export function ServicePicker({
  value,
  onChange,
  current,
  label = 'Послуга',
  invalid,
  describedBy,
}: Props) {
  const id = useId()
  const query = useServicesList({})
  const services = query.data?.items ?? []
  const inactiveCurrent = current && !services.some((s) => s.id === current.id) ? current : null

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
          const picked = services.find((s) => s.id === e.target.value)
          if (picked) onChange(picked)
        }}
      >
        <option value="" disabled>
          {query.isPending ? 'Завантаження…' : 'Виберіть послугу'}
        </option>
        {inactiveCurrent && (
          <option value={inactiveCurrent.id} disabled>
            {inactiveCurrent.name} (неактивна)
          </option>
        )}
        {services.map((s) => (
          <option key={s.id} value={s.id}>
            {s.name} · {formatMoney(s.price)} · {formatDuration(s.durationMinutes)}
          </option>
        ))}
      </select>
    </>
  )
}
