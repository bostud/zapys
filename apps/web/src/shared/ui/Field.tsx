import type { ComponentProps } from 'react'

type Props = ComponentProps<'input'> & { id: string; label: string; error?: string }

/** An input with its label and, when there is one, the error tied to it. */
export function Field({ id, label, error, ...input }: Props) {
  return (
    <div className="field">
      <label htmlFor={id}>{label}</label>
      <input
        id={id}
        aria-invalid={error ? true : undefined}
        aria-describedby={error ? `${id}-error` : undefined}
        {...input}
      />
      {error && (
        <p id={`${id}-error`} className="field-error">
          {error}
        </p>
      )}
    </div>
  )
}
