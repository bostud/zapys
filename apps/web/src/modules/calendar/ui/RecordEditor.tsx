import { type CSSProperties, type FormEvent, useEffect, useId, useState } from 'react'
import { fieldErrorCodes } from '../../../shared/api/fieldErrors'
import { formatMoneyInput, parseMoneyInput } from '../../../shared/format/money'
import { NARROW, useMediaQuery } from '../../../shared/hooks/useMediaQuery'
import type { PersonRef } from '../../people/domain/person'
import { PersonPicker } from '../../people/ui/PersonPicker'
import { DURATION_OPTIONS, formatDuration } from '../../services/domain/service'
import { ServicePicker } from '../../services/ui/ServicePicker'
import { zonedInstant, zonedParts } from '../application/time'
import { type CalendarRecord, NOTE_MAX_LENGTH, type RecordInput } from '../domain/record'
import { recordFieldMessage } from './fieldMessages'
import { useCreateRecord, useRecordAction, useUpdateRecord } from './queries'

type Props = {
  tz: string
  onClose: () => void
  /** Where the click was, to open next to it on a wide screen. */
  anchor?: DOMRect
  /** Called after a new record is created, before onClose. */
  onSaved?: () => void
} & (
  | {
      start: { date: string; time: string }
      /** The person to book, chosen before the slot (calendar opened from a person). */
      person?: PersonRef
      record?: undefined
    }
  | { record: CalendarRecord; start?: undefined; person?: undefined }
)

const POPOVER_WIDTH = 360

/**
 * Creates or edits a record in place (calendar spec «Створення запису на
 * порожньому місці», «Редагування запису на місці»): a popover next to the
 * slot or record on a wide screen, a bottom sheet on a narrow one.
 */
export function RecordEditor(props: Props) {
  const { tz, onClose, onSaved, anchor, record } = props
  const titleId = useId()
  const narrow = useMediaQuery(NARROW)
  const initial = record ? zonedParts(record.startsAt, tz) : props.start!

  const [person, setPerson] = useState<PersonRef | null>(
    record
      ? { id: record.personId, fullName: record.personName, archived: false }
      : (props.person ?? null),
  )
  const [service, setService] = useState(
    record ? { id: record.serviceId, name: record.serviceName } : null,
  )
  const [date, setDate] = useState(initial.date)
  const [time, setTime] = useState(initial.time)
  const [duration, setDuration] = useState(record?.durationMinutes ?? 60)
  const [price, setPrice] = useState(record ? formatMoneyInput(record.price.amount) : '')
  const [note, setNote] = useState(record?.note ?? '')
  const [errors, setErrors] = useState<Record<string, string>>({})
  const [failed, setFailed] = useState(false)
  const [confirmDelete, setConfirmDelete] = useState(false)

  const create = useCreateRecord()
  const update = useUpdateRecord(record?.id ?? '')
  const action = useRecordAction(record?.id ?? '')
  const busy = create.isPending || update.isPending || action.isPending

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => e.key === 'Escape' && onClose()
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [onClose])

  const fail = (err: unknown) => {
    const fields = fieldErrorCodes(err)
    if (fields) setErrors(fields)
    else setFailed(true)
  }

  const submit = (e: FormEvent) => {
    e.preventDefault()
    const minor = parseMoneyInput(price)
    const local: Record<string, string> = {}
    if (!person) local.personId = 'required'
    if (!service) local.serviceId = 'required'
    if (!date || !time) local.startsAt = 'required'
    if (minor === null) local.price = 'invalid'
    setFailed(false)
    setErrors(local)
    if (Object.keys(local).length > 0) return

    const input: RecordInput = {
      personId: person!.id,
      serviceId: service!.id,
      startsAt: zonedInstant(date, time, tz),
      durationMinutes: duration,
      price: minor!,
      note,
    }
    if (!record) {
      create.mutateAsync(input).then(() => {
        onSaved?.()
        onClose()
      }, fail)
      return
    }
    const startsAt = input.startsAt
    const preview: CalendarRecord = {
      ...record,
      personId: input.personId,
      personName: person!.fullName,
      serviceId: input.serviceId,
      serviceName: service!.name,
      startsAt,
      endsAt: new Date(new Date(startsAt).getTime() + duration * 60000).toISOString(),
      durationMinutes: duration,
      price: { ...record.price, amount: minor! },
      note,
    }
    update.mutateAsync({ input, preview }).then(onClose, fail)
  }

  const run = (what: 'cancel' | 'restore' | 'remove') =>
    action.mutateAsync(what).then(onClose, fail)

  const msg = (field: string) => recordFieldMessage(field, errors[field])
  const fieldProps = (id: string, key: string) => ({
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

  const cancelled = record?.status === 'cancelled'
  const style: CSSProperties | undefined = narrow || !anchor ? undefined : popoverPosition(anchor)

  return (
    <>
      <div className="editor-backdrop" onClick={onClose} aria-hidden="true" />
      <div
        role="dialog"
        aria-labelledby={titleId}
        className={narrow ? 'editor editor--sheet' : 'editor editor--popover'}
        style={style}
      >
        <div className="editor__head">
          <h3 id={titleId}>{record ? 'Запис' : 'Новий запис'}</h3>
          {cancelled && <span className="badge">Скасовано</span>}
          <button type="button" onClick={onClose}>
            Закрити
          </button>
        </div>
        <form className="org-form" onSubmit={submit} noValidate>
          <PersonPicker label="Людина" value={person} onChange={setPerson} />
          {error('record-person', 'personId')}

          <ServicePicker
            value={service?.id ?? null}
            current={record ? { id: record.serviceId, name: record.serviceName } : undefined}
            invalid={!!msg('serviceId')}
            onChange={(s) => {
              setService({ id: s.id, name: s.name })
              // A newly chosen service brings its duration and price (both editable).
              setDuration(s.durationMinutes)
              setPrice(formatMoneyInput(s.price.amount))
            }}
          />
          {error('record-service', 'serviceId')}

          <div className="editor__row">
            <span>
              <label htmlFor="record-date">Дата</label>
              <input
                type="date"
                value={date}
                onChange={(e) => setDate(e.target.value)}
                {...fieldProps('record-date', 'startsAt')}
              />
            </span>
            <span>
              <label htmlFor="record-time">Час</label>
              <input
                type="time"
                step={300}
                value={time}
                onChange={(e) => setTime(e.target.value)}
                {...fieldProps('record-time', 'startsAt')}
              />
            </span>
          </div>
          {error('record-date', 'startsAt')}

          <div className="editor__row">
            <span>
              <label htmlFor="record-duration">Тривалість</label>
              <select
                value={duration}
                onChange={(e) => setDuration(Number(e.target.value))}
                {...fieldProps('record-duration', 'durationMinutes')}
              >
                {DURATION_OPTIONS.map((m) => (
                  <option key={m} value={m}>
                    {formatDuration(m)}
                  </option>
                ))}
              </select>
            </span>
            <span>
              <label htmlFor="record-price">Ціна</label>
              <input
                inputMode="decimal"
                autoComplete="off"
                value={price}
                onChange={(e) => setPrice(e.target.value)}
                {...fieldProps('record-price', 'price')}
              />
            </span>
          </div>
          {error('record-duration', 'durationMinutes')}
          {error('record-price', 'price')}

          <label htmlFor="record-note">Нотатка</label>
          <textarea
            rows={2}
            maxLength={NOTE_MAX_LENGTH}
            value={note}
            onChange={(e) => setNote(e.target.value)}
            {...fieldProps('record-note', 'note')}
          />
          {error('record-note', 'note')}

          {failed && (
            <p role="alert" className="field-error">
              Не вдалося зберегти. Спробуйте ще раз.
            </p>
          )}
          <button type="submit" disabled={busy}>
            Зберегти
          </button>
        </form>

        {record && (
          <div className="editor__actions">
            {cancelled ? (
              <button type="button" disabled={busy} onClick={() => run('restore')}>
                Відновити
              </button>
            ) : (
              <button type="button" disabled={busy} onClick={() => run('cancel')}>
                Скасувати запис
              </button>
            )}
            {confirmDelete ? (
              <div role="group" aria-label="Підтвердження" className="editor__confirm">
                <p>Видалити запис назавжди?</p>
                <button
                  type="button"
                  className="danger"
                  disabled={busy}
                  onClick={() => run('remove')}
                >
                  Так, видалити
                </button>
                <button type="button" onClick={() => setConfirmDelete(false)}>
                  Ні
                </button>
              </div>
            ) : (
              <button type="button" className="danger" onClick={() => setConfirmDelete(true)}>
                Видалити
              </button>
            )}
          </div>
        )}
      </div>
    </>
  )
}

/** Next to the anchor, inside the viewport. */
function popoverPosition(anchor: DOMRect): CSSProperties {
  const margin = 8
  const vw = window.innerWidth || 1024
  const vh = window.innerHeight || 768
  const fitsRight = anchor.right + margin + POPOVER_WIDTH <= vw
  const left = fitsRight
    ? anchor.right + margin
    : Math.max(margin, anchor.left - margin - POPOVER_WIDTH)
  const top = Math.min(Math.max(margin, anchor.top), Math.max(margin, vh - 560))
  // On a short window the editor scrolls inside instead of running off the bottom.
  return {
    top: `${top}px`,
    left: `${left}px`,
    width: `${POPOVER_WIDTH}px`,
    maxHeight: `${vh - top - margin}px`,
  }
}
