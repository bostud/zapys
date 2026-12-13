import { type FormEvent, useState } from 'react'
import { ApiError } from '../../../shared/api/client'
import { fieldErrorCodes } from '../../../shared/api/fieldErrors'
import { formatMoneyInput, parseMoneyInput } from '../../../shared/format/money'
import {
  DURATION_OPTIONS,
  formatDuration,
  NAME_MAX_LENGTH,
  type Service,
  type ServiceInput,
} from '../domain/service'
import { serviceFieldMessage } from './fieldMessages'

type Props = {
  /** The service being edited; absent when adding one. */
  initial?: Service
  onSubmit: (input: ServiceInput) => Promise<Service>
  onSaved: (service: Service) => void
}

const DEFAULT_DURATION = 60

export function ServiceForm({ initial, onSubmit, onSaved }: Props) {
  const [name, setName] = useState(initial?.name ?? '')
  const [price, setPrice] = useState(initial ? formatMoneyInput(initial.price.amount) : '')
  const [duration, setDuration] = useState(initial?.durationMinutes ?? DEFAULT_DURATION)
  const [errors, setErrors] = useState<Record<string, string>>({})
  const [failed, setFailed] = useState(false)
  const [busy, setBusy] = useState(false)

  const submit = (e: FormEvent) => {
    e.preventDefault()
    const minor = parseMoneyInput(price)
    if (minor === null) {
      setErrors({ price: 'invalid' })
      return
    }
    setBusy(true)
    setFailed(false)
    setErrors({})
    onSubmit({ name, price: minor, durationMinutes: duration }).then(onSaved, (err: unknown) => {
      setBusy(false)
      const fields = fieldErrorCodes(err)
      if (fields) setErrors(fields)
      else if (err instanceof ApiError && err.code === 'service_name_taken')
        setErrors({ name: 'taken' })
      else setFailed(true)
    })
  }

  const msg = (field: string) => serviceFieldMessage(field, errors[field])
  const field = (id: string, key: string) => ({
    'aria-invalid': msg(key) ? true : undefined,
    'aria-describedby': msg(key) ? `${id}-error` : undefined,
  })
  const error = (id: string, key: string) =>
    msg(key) && (
      <p id={`${id}-error`} className="field-error">
        {msg(key)}
      </p>
    )

  return (
    <form className="org-form" onSubmit={submit} noValidate>
      <label htmlFor="service-name">Назва</label>
      <input
        id="service-name"
        value={name}
        onChange={(e) => setName(e.target.value)}
        maxLength={NAME_MAX_LENGTH}
        required
        autoFocus={!initial}
        {...field('service-name', 'name')}
      />
      {error('service-name', 'name')}

      <label htmlFor="service-price">Вартість</label>
      <input
        id="service-price"
        inputMode="decimal"
        autoComplete="off"
        placeholder="600,00"
        value={price}
        onChange={(e) => setPrice(e.target.value)}
        {...field('service-price', 'price')}
      />
      {error('service-price', 'price')}

      <label htmlFor="service-duration">Тривалість</label>
      <select
        id="service-duration"
        value={duration}
        onChange={(e) => setDuration(Number(e.target.value))}
        {...field('service-duration', 'durationMinutes')}
      >
        {DURATION_OPTIONS.map((m) => (
          <option key={m} value={m}>
            {formatDuration(m)}
          </option>
        ))}
      </select>
      {error('service-duration', 'durationMinutes')}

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
