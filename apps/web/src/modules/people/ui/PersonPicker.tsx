import { useId, useState } from 'react'
import { useDebounced } from '../../../shared/hooks/useDebounced'
import type { PersonRef } from '../domain/person'
import { fetchPeopleApi } from '../infrastructure/fetchPeopleApi'
import { usePeopleSearch } from './queries'

type Props = {
  label: string
  value: PersonRef | null
  onChange: (person: PersonRef | null) => void
  /** Offer «Додати "…"» to create a person from the typed name. */
  allowCreate?: boolean
  /** A person who must not be offered (e.g. the one being edited). */
  excludeId?: string
}

/** Searchable person field offering only active people (people spec). */
export function PersonPicker({ label, value, onChange, allowCreate = false, excludeId }: Props) {
  const id = useId()
  const [text, setText] = useState(value?.fullName ?? '')
  const [open, setOpen] = useState(false)
  const [creating, setCreating] = useState(false)
  const query = useDebounced(text.trim(), 250)
  const searching = open && query !== '' && query !== value?.fullName
  const results = usePeopleSearch(query, searching)

  const options = (results.data?.items ?? []).filter((p) => p.id !== excludeId && !p.archived)
  const exact = options.some(
    (p) => p.fullName.toLocaleLowerCase('uk') === query.toLocaleLowerCase('uk'),
  )
  const showCreate = allowCreate && searching && !results.isPending && !exact
  const expanded = searching && (options.length > 0 || showCreate)

  const select = (person: PersonRef | null) => {
    onChange(person)
    setText(person?.fullName ?? '')
    setOpen(false)
  }

  const create = () => {
    setCreating(true)
    fetchPeopleApi
      .create({ fullName: query, phone: null, socialLinks: [], referredById: null })
      .then((p) => select({ id: p.id, fullName: p.fullName, archived: false }))
      .finally(() => setCreating(false))
  }

  return (
    <div className="picker">
      <label htmlFor={`${id}-input`}>{label}</label>
      <div className="picker__field">
        <input
          id={`${id}-input`}
          role="combobox"
          aria-expanded={expanded}
          aria-controls={`${id}-list`}
          aria-autocomplete="list"
          autoComplete="off"
          value={text}
          onChange={(e) => {
            setText(e.target.value)
            setOpen(true)
            if (value) onChange(null)
          }}
          onFocus={() => setOpen(true)}
        />
        {value && (
          <button type="button" aria-label={`Очистити: ${label}`} onClick={() => select(null)}>
            ×
          </button>
        )}
      </div>
      {expanded && (
        <ul id={`${id}-list`} role="listbox" aria-label={label} className="picker__list">
          {options.map((p) => (
            <li
              key={p.id}
              role="option"
              aria-selected={value?.id === p.id}
              tabIndex={-1}
              onClick={() => select({ id: p.id, fullName: p.fullName, archived: p.archived })}
            >
              {p.fullName}
            </li>
          ))}
          {showCreate && (
            <li
              role="option"
              aria-selected={false}
              aria-disabled={creating}
              tabIndex={-1}
              onClick={create}
            >
              Додати «{query}»
            </li>
          )}
        </ul>
      )}
    </div>
  )
}
