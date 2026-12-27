import { type FormEvent, useMemo, useState } from 'react'
import { fieldErrorCodes } from '../../../shared/api/fieldErrors'
import { useAnalytics } from '../../analytics/ui/analyticsContext'
import { browserTimezone, timezoneOptions } from '../application/timezones'
import {
  CURRENCIES,
  DEFAULT_CURRENCY,
  NAME_MAX_LENGTH,
  type Organization,
} from '../domain/organization'
import { fetchOrganizationApi } from '../infrastructure/fetchOrganizationApi'
import type { OrganizationApi } from '../application/ports'
import { fieldMessage } from './fieldMessages'

type Props = {
  onCreated: (organization: Organization) => void
  api?: OrganizationApi
}

export function CreateOrganizationForm({ onCreated, api = fetchOrganizationApi }: Props) {
  const [name, setName] = useState('')
  const [currency, setCurrency] = useState<string>(DEFAULT_CURRENCY)
  const [timezone, setTimezone] = useState(browserTimezone)
  const zones = useMemo(() => timezoneOptions(timezone), [timezone])
  const [errors, setErrors] = useState<Record<string, string>>({})
  const [failed, setFailed] = useState(false)
  const [busy, setBusy] = useState(false)
  const analytics = useAnalytics()

  const submit = (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    setFailed(false)
    const created = (organization: Organization) => {
      analytics.event('organization_created')
      onCreated(organization)
    }
    api.create({ name: name.trim(), currency, timezone }).then(created, (err: unknown) => {
      setBusy(false)
      const fields = fieldErrorCodes(err)
      if (fields) setErrors(fields)
      else setFailed(true)
    })
  }

  const nameError = fieldMessage('name', errors.name)
  const currencyError = fieldMessage('currency', errors.currency)
  const timezoneError = fieldMessage('timezone', errors.timezone)

  return (
    <form className="org-form" onSubmit={submit} noValidate>
      <h2>Створіть організацію</h2>
      <p>Усі люди, записи, послуги, склад і продажі належатимуть їй.</p>

      <label htmlFor="org-name">Назва</label>
      <input
        id="org-name"
        value={name}
        onChange={(e) => setName(e.target.value)}
        maxLength={NAME_MAX_LENGTH}
        required
        autoFocus
        aria-invalid={nameError ? true : undefined}
        aria-describedby={nameError ? 'org-name-error' : undefined}
      />
      {nameError && (
        <p id="org-name-error" className="field-error">
          {nameError}
        </p>
      )}

      <label htmlFor="org-currency">Валюта</label>
      <select
        id="org-currency"
        value={currency}
        onChange={(e) => setCurrency(e.target.value)}
        aria-invalid={currencyError ? true : undefined}
        aria-describedby="org-currency-hint"
      >
        {CURRENCIES.map((c) => (
          <option key={c} value={c}>
            {c}
          </option>
        ))}
      </select>
      <p id="org-currency-hint" className="field-hint">
        Валюту не можна буде змінити після створення.
      </p>
      {currencyError && <p className="field-error">{currencyError}</p>}

      <label htmlFor="org-timezone">Часовий пояс</label>
      <select
        id="org-timezone"
        value={timezone}
        onChange={(e) => setTimezone(e.target.value)}
        aria-invalid={timezoneError ? true : undefined}
      >
        {zones.map((z) => (
          <option key={z} value={z}>
            {z}
          </option>
        ))}
      </select>
      {timezoneError && <p className="field-error">{timezoneError}</p>}

      {failed && (
        <p role="alert" className="field-error">
          Не вдалося створити організацію. Спробуйте ще раз.
        </p>
      )}
      <button type="submit" disabled={busy}>
        Створити
      </button>
    </form>
  )
}
