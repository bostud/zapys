import { type FormEvent, useEffect, useState } from 'react'
import { Link } from 'react-router'
import { zonedInstant, zonedParts } from '../../modules/calendar/application/time'
import type { CalendarRecord } from '../../modules/calendar/domain/record'
import { recordFieldMessage } from '../../modules/calendar/ui/fieldMessages'
import { useRecordAction, useRecords, useUpdateRecord } from '../../modules/calendar/ui/queries'
import { fieldErrorCodes } from '../../shared/api/fieldErrors'
import { servicePath } from '../../shared/routes'
import { durationUntil, nowIndex, type RowState, rowState, todayRange } from './agenda'

type Props = { tz: string; now: Date; today: string }

/** The phone's clock, ticking once a minute; `initial` is the first reading. */
function useClock(initial: Date): Date {
  const [now, setNow] = useState(initial)
  useEffect(() => {
    const id = setInterval(() => setNow(new Date()), 60_000)
    return () => clearInterval(id)
  }, [])
  return now
}

const byStart = (a: CalendarRecord, b: CalendarRecord) =>
  new Date(a.startsAt).getTime() - new Date(b.startsAt).getTime()

/**
 * «Сьогодні» on the home page (home-dashboard spec): today's records by time
 * with a «Зараз» marker, and finish, cancel, restore and reschedule in place. Shares
 * today's records query with the calendar tile.
 */
export function TodayAgenda({ tz, now: initial, today }: Props) {
  const now = useClock(initial)
  const records = useRecords(todayRange(today, tz))
  const [editing, setEditing] = useState<string | null>(null)

  let body
  if (records.isPending) body = <p className="agenda__note">Завантаження…</p>
  else if (records.isError) body = <p className="agenda__note">Не вдалося завантажити записи</p>
  else if (records.data.length === 0)
    body = <p className="agenda__note">На сьогодні записів немає</p>
  else {
    const sorted = [...records.data].sort(byStart)
    const at = nowIndex(sorted, now)
    const marker = (
      <li key="now" className="agenda__now">
        <span>Зараз {zonedParts(now, tz).time}</span>
      </li>
    )
    const rows = sorted.map((r) => (
      <TodayRow
        key={r.id}
        record={r}
        state={rowState(r, now)}
        now={now}
        tz={tz}
        editing={editing === r.id}
        onEdit={() => setEditing(r.id)}
        onClose={() => setEditing(null)}
      />
    ))
    body = (
      <ol className="agenda__list" aria-label="Записи на сьогодні">
        {[...rows.slice(0, at), marker, ...rows.slice(at)]}
      </ol>
    )
  }

  return (
    <section className="card agenda" aria-labelledby="agenda-title">
      <h3 id="agenda-title" className="agenda__title">
        <Link to={servicePath(`/calendar?view=day&date=${today}`)}>Сьогодні</Link>
      </h3>
      {body}
    </section>
  )
}

type RowProps = {
  record: CalendarRecord
  state: RowState
  now: Date
  tz: string
  editing: boolean
  onEdit: () => void
  onClose: () => void
}

function TodayRow({ record, state, now, tz, editing, onEdit, onClose }: RowProps) {
  const action = useRecordAction(record.id)
  const finish = useUpdateRecord(record.id)
  const start = zonedParts(record.startsAt, tz).time
  const end = zonedParts(record.endsAt, tz).time
  // Gives each action its record: «Скасувати запис 12:00, Олена».
  const about = `запис ${start}, ${record.personName}`
  const cancelled = state === 'cancelled'

  // Ends it at the time the block shows, so the row turns past at once.
  function finishNow() {
    const durationMinutes = durationUntil(record, now)
    const endsAt = new Date(new Date(record.startsAt).getTime() + durationMinutes * 60000)
    finish.mutate({
      input: { durationMinutes },
      preview: { ...record, durationMinutes, endsAt: endsAt.toISOString() },
    })
  }

  return (
    <li className={`agenda__row agenda__row--${state}`}>
      <div className="agenda__main">
        <time className="agenda__time" dateTime={record.startsAt}>
          {start}–{end}
        </time>
        <span className="agenda__who">{record.personName}</span>
        <span className="agenda__what">{record.serviceName}</span>
        {state === 'ongoing' && <span className="badge badge--accent">Триває</span>}
        {state === 'past' && <span className="badge badge--done">Завершено</span>}
        {cancelled && <span className="badge">Скасовано</span>}
      </div>
      <div className="agenda__actions">
        {cancelled ? (
          <button
            type="button"
            aria-label={`Відновити ${about}`}
            disabled={action.isPending}
            onClick={() => action.mutate('restore')}
          >
            Відновити
          </button>
        ) : (
          <>
            {state === 'ongoing' && (
              <button
                type="button"
                className="btn--soft"
                aria-label={`Завершити ${about}`}
                disabled={finish.isPending}
                onClick={finishNow}
              >
                Завершити
              </button>
            )}
            <button
              type="button"
              aria-label={`Перенести ${about}`}
              aria-expanded={editing}
              onClick={editing ? onClose : onEdit}
            >
              Перенести
            </button>
            <button
              type="button"
              aria-label={`Скасувати ${about}`}
              disabled={action.isPending}
              onClick={() => action.mutate('cancel')}
            >
              Скасувати
            </button>
          </>
        )}
      </div>
      {(action.isError || finish.isError) && (
        <p className="field-error" role="alert">
          Не вдалося змінити запис
        </p>
      )}
      {editing && !cancelled && (
        <MoveForm record={record} tz={tz} label={`Перенести ${about}`} onClose={onClose} />
      )}
    </li>
  )
}

type MoveProps = { record: CalendarRecord; tz: string; label: string; onClose: () => void }

/** Changes only the start; duration, price and note stay (PATCH startsAt). */
function MoveForm({ record, tz, label, onClose }: MoveProps) {
  const initial = zonedParts(record.startsAt, tz)
  const [date, setDate] = useState(initial.date)
  const [time, setTime] = useState(initial.time)
  const [error, setError] = useState<string | null>(null)
  const update = useUpdateRecord(record.id)
  const id = `move-${record.id}`

  function submit(e: FormEvent) {
    e.preventDefault()
    if (!date || !time) {
      setError(recordFieldMessage('startsAt', 'required')!)
      return
    }
    const startsAt = zonedInstant(date, time, tz)
    const preview: CalendarRecord = {
      ...record,
      startsAt,
      endsAt: new Date(new Date(startsAt).getTime() + record.durationMinutes * 60000).toISOString(),
    }
    setError(null)
    update.mutateAsync({ input: { startsAt }, preview }).then(onClose, (err: unknown) => {
      const code = fieldErrorCodes(err)?.startsAt
      setError(recordFieldMessage('startsAt', code) ?? 'Не вдалося перенести запис')
    })
  }

  return (
    <form className="agenda__move" aria-label={label} onSubmit={submit} noValidate>
      <div className="agenda__field">
        <label htmlFor={`${id}-date`}>Дата</label>
        <input
          id={`${id}-date`}
          type="date"
          value={date}
          onChange={(e) => setDate(e.target.value)}
          aria-invalid={error ? true : undefined}
        />
      </div>
      <div className="agenda__field">
        <label htmlFor={`${id}-time`}>Час</label>
        <input
          id={`${id}-time`}
          type="time"
          step={300}
          value={time}
          onChange={(e) => setTime(e.target.value)}
          aria-invalid={error ? true : undefined}
        />
      </div>
      {error && (
        <p className="field-error" role="alert">
          {error}
        </p>
      )}
      <div className="agenda__move-actions">
        <button type="submit" className="btn btn--primary" disabled={update.isPending}>
          Зберегти
        </button>
        <button type="button" onClick={onClose}>
          Закрити
        </button>
      </div>
    </form>
  )
}
