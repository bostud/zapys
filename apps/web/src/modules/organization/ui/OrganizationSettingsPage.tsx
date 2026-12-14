import { type FormEvent, useMemo, useState } from 'react'
import { Link } from 'react-router'
import { fieldErrorCodes } from '../../../shared/api/fieldErrors'
import type { OrganizationApi } from '../application/ports'
import { timezoneOptions } from '../application/timezones'
import { NAME_MAX_LENGTH } from '../domain/organization'
import { fetchOrganizationApi } from '../infrastructure/fetchOrganizationApi'
import { fieldMessage } from './fieldMessages'
import { useOrganization } from './organizationContext'
import { servicePath } from '../../../shared/routes'

export function OrganizationSettingsPage({
  api = fetchOrganizationApi,
}: {
  api?: OrganizationApi
}) {
  const { organization, set } = useOrganization()
  const [name, setName] = useState(organization.name)
  const [timezone, setTimezone] = useState(organization.timezone)
  const zones = useMemo(() => timezoneOptions(timezone), [timezone])
  const [errors, setErrors] = useState<Record<string, string>>({})
  const [status, setStatus] = useState<'idle' | 'saving' | 'saved' | 'failed'>('idle')

  const submit = (e: FormEvent) => {
    e.preventDefault()
    setStatus('saving')
    setErrors({})
    api.update({ name: name.trim(), timezone }).then(
      (updated) => {
        set(updated)
        setName(updated.name)
        setStatus('saved')
      },
      (err: unknown) => {
        const fields = fieldErrorCodes(err)
        if (fields) setErrors(fields)
        setStatus(fields ? 'idle' : 'failed')
      },
    )
  }

  const nameError = fieldMessage('name', errors.name)
  const timezoneError = fieldMessage('timezone', errors.timezone)

  return (
    <section className="section">
      <p>
        <Link to={servicePath()}>← Головна</Link>
      </p>
      <form className="org-form" onSubmit={submit} noValidate>
        <h2>Налаштування організації</h2>

        <label htmlFor="org-name">Назва</label>
        <input
          id="org-name"
          value={name}
          onChange={(e) => {
            setName(e.target.value)
            setStatus('idle')
          }}
          maxLength={NAME_MAX_LENGTH}
          required
          aria-invalid={nameError ? true : undefined}
          aria-describedby={nameError ? 'org-name-error' : undefined}
        />
        {nameError && (
          <p id="org-name-error" className="field-error">
            {nameError}
          </p>
        )}

        <label htmlFor="org-currency">Валюта</label>
        <input
          id="org-currency"
          value={organization.currency}
          readOnly
          aria-describedby="org-currency-hint"
        />
        <p id="org-currency-hint" className="field-hint">
          Валюту обрано під час створення, змінити її не можна.
        </p>

        <label htmlFor="org-timezone">Часовий пояс</label>
        <select
          id="org-timezone"
          value={timezone}
          onChange={(e) => {
            setTimezone(e.target.value)
            setStatus('idle')
          }}
          aria-invalid={timezoneError ? true : undefined}
        >
          {zones.map((z) => (
            <option key={z} value={z}>
              {z}
            </option>
          ))}
        </select>
        {timezoneError && <p className="field-error">{timezoneError}</p>}

        <button type="submit" disabled={status === 'saving'}>
          Зберегти
        </button>
        <p role="status" className="form-status">
          {status === 'saved' && 'Збережено'}
          {status === 'failed' && 'Не вдалося зберегти. Спробуйте ще раз.'}
        </p>
      </form>
    </section>
  )
}
