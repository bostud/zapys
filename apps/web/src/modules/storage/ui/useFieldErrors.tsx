import { useState } from 'react'
import { storageFieldMessage } from './fieldMessages'

/** Field error state of a form and the props and messages it renders. */
export function useFieldErrors() {
  const [errors, setErrors] = useState<Record<string, string>>({})
  const msg = (key: string) => storageFieldMessage(key, errors[key])
  const field = (id: string, key: string) => ({
    id,
    'aria-invalid': msg(key) ? true : undefined,
    'aria-describedby': msg(key) ? `${id}-error` : undefined,
  })
  const error = (id: string, key: string) =>
    msg(key) && (
      <p id={`${id}-error`} className="field-error">
        {msg(key)}
      </p>
    )
  return { errors, setErrors, field, error }
}
