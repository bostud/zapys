import { type FormEvent, useState } from 'react'
import { fieldErrorCodes } from '../../../shared/api/fieldErrors'
import {
  DEFAULT_PHONE_PREFIX,
  formatPhoneInput,
  isValidPhone,
  phoneToSend,
} from '../application/phone'
import {
  FULL_NAME_MAX_LENGTH,
  MAX_SOCIAL_LINKS,
  type Person,
  type PersonInput,
  type PersonRef,
} from '../domain/person'
import { personFieldMessage } from './fieldMessages'
import { PersonPicker } from './PersonPicker'

type Props = {
  /** The person being edited; absent when adding one. */
  initial?: {
    id: string
    fullName: string
    phone: string | null
    socialLinks: string[]
    referredBy: PersonRef | null
  }
  onSubmit: (input: PersonInput) => Promise<Person>
  onSaved: (person: Person) => void
}

export function PersonForm({ initial, onSubmit, onSaved }: Props) {
  const [fullName, setFullName] = useState(initial?.fullName ?? '')
  const [phone, setPhone] = useState(
    initial?.phone ? formatPhoneInput(initial.phone) : DEFAULT_PHONE_PREFIX,
  )
  const [links, setLinks] = useState<string[]>(initial?.socialLinks ?? [])
  const [referredBy, setReferredBy] = useState<PersonRef | null>(initial?.referredBy ?? null)
  const [errors, setErrors] = useState<Record<string, string>>({})
  const [failed, setFailed] = useState(false)
  const [busy, setBusy] = useState(false)

  const submit = (e: FormEvent) => {
    e.preventDefault()
    const phoneValue = phoneToSend(phone)
    if (phoneValue && !isValidPhone(phoneValue)) {
      setErrors({ phone: 'invalid' })
      return
    }
    setBusy(true)
    setFailed(false)
    setErrors({})
    onSubmit({
      fullName,
      phone: phoneValue,
      socialLinks: links.map((l) => l.trim()).filter(Boolean),
      referredById: referredBy?.id ?? null,
    }).then(onSaved, (err: unknown) => {
      setBusy(false)
      const fields = fieldErrorCodes(err)
      if (fields) setErrors(fields)
      else setFailed(true)
    })
  }

  const msg = (field: string) => personFieldMessage(field, errors[field])
  const nameError = msg('fullName')
  const phoneError = msg('phone')

  return (
    <form className="org-form" onSubmit={submit} noValidate>
      <label htmlFor="person-name">Повне ім'я</label>
      <input
        id="person-name"
        value={fullName}
        onChange={(e) => setFullName(e.target.value)}
        maxLength={FULL_NAME_MAX_LENGTH}
        required
        autoFocus={!initial}
        aria-invalid={nameError ? true : undefined}
        aria-describedby={nameError ? 'person-name-error' : undefined}
      />
      {nameError && (
        <p id="person-name-error" className="field-error">
          {nameError}
        </p>
      )}

      <label htmlFor="person-phone">Телефон</label>
      <input
        id="person-phone"
        type="tel"
        inputMode="tel"
        autoComplete="off"
        value={phone}
        onChange={(e) => setPhone(formatPhoneInput(e.target.value))}
        aria-invalid={phoneError ? true : undefined}
        aria-describedby={phoneError ? 'person-phone-error' : undefined}
      />
      {phoneError && (
        <p id="person-phone-error" className="field-error">
          {phoneError}
        </p>
      )}

      <fieldset className="links">
        <legend>Соцмережі</legend>
        {links.map((link, i) => {
          const linkError = msg(`socialLinks.${i}`)
          return (
            <div key={i} className="links__row">
              <input
                aria-label={`Посилання ${i + 1}`}
                type="url"
                inputMode="url"
                placeholder="https://instagram.com/…"
                value={link}
                onChange={(e) => setLinks(links.map((l, j) => (j === i ? e.target.value : l)))}
                aria-invalid={linkError ? true : undefined}
              />
              <button
                type="button"
                aria-label={`Видалити посилання ${i + 1}`}
                onClick={() => setLinks(links.filter((_, j) => j !== i))}
              >
                ×
              </button>
              {linkError && <p className="field-error">{linkError}</p>}
            </div>
          )
        })}
        {msg('socialLinks') && <p className="field-error">{msg('socialLinks')}</p>}
        <button
          type="button"
          onClick={() => setLinks([...links, ''])}
          disabled={links.length >= MAX_SOCIAL_LINKS}
        >
          Додати посилання
        </button>
      </fieldset>

      <PersonPicker
        label="Від кого"
        value={referredBy}
        onChange={setReferredBy}
        excludeId={initial?.id}
      />
      {msg('referredById') && <p className="field-error">{msg('referredById')}</p>}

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
