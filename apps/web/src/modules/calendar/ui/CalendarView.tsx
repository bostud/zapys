import type { DatesSetArg, EventClickArg, EventContentArg, EventInput } from '@fullcalendar/core'
import ukLocale from '@fullcalendar/core/locales/uk'
import dayGridPlugin from '@fullcalendar/daygrid'
import interactionPlugin, { type DateClickArg } from '@fullcalendar/interaction'
import luxonPlugin from '@fullcalendar/luxon3'
import FullCalendar from '@fullcalendar/react'
import timeGridPlugin from '@fullcalendar/timegrid'
import { useEffect, useMemo, useRef, useState } from 'react'
import { useSearchParams } from 'react-router'
import { NARROW, useMediaQuery } from '../../../shared/hooks/useMediaQuery'
import { ofDate, periodLabel } from '../../../shared/period/period'
import { slotStart, todayIn, zonedParts } from '../application/time'
import { type CalendarRecord, type CalendarViewKind, parseView } from '../domain/record'
import { serviceColor } from '../domain/serviceColor'
import { useRecords } from './queries'
import { DayStrip } from './DayStrip'
import { RecordEditor } from './RecordEditor'

type Props = {
  /** The organization's time zone. */
  tz: string
  /** For tests; defaults to the real clock. */
  now?: Date
}

const FC_VIEW: Record<CalendarViewKind, string> = {
  day: 'timeGridDay',
  week: 'timeGridWeek',
  month: 'dayGridMonth',
}
const VIEW_OF: Record<string, CalendarViewKind> = {
  timeGridDay: 'day',
  timeGridWeek: 'week',
  dayGridMonth: 'month',
}
const VIEW_LABEL: Record<CalendarViewKind, string> = {
  day: 'День',
  week: 'Тиждень',
  month: 'Місяць',
}

type Editor =
  | { kind: 'new'; start: { date: string; time: string }; anchor?: DOMRect }
  | { kind: 'edit'; record: CalendarRecord; anchor?: DOMRect }

/**
 * Day, week and month views (calendar spec «Вигляди календаря»). View and
 * date live in the address; a click on an empty place or on a record opens
 * the editor in place.
 */
export function CalendarView({ tz, now }: Props) {
  const [params, setParams] = useSearchParams()
  // Without a view in the address: a day on phones, a week on wider screens.
  const narrow = useMediaQuery(NARROW)
  const view = parseView(params.get('view')) ?? (narrow ? 'day' : 'week')
  const date = params.get('date') ?? todayIn(tz, now)
  const ref = useRef<FullCalendar>(null)
  const [range, setRange] = useState<{ from: string; to: string } | null>(null)
  const [editor, setEditor] = useState<Editor | null>(null)
  const records = useRecords(range)

  // A person chosen before the slot (calendar spec «Запис для вибраної людини»).
  const personId = params.get('person')
  const personName = params.get('personName')
  const chosen =
    personId && personName ? { id: personId, fullName: personName, archived: false } : null
  const forgetPerson = () =>
    setParams(
      (prev) => {
        const next = new URLSearchParams(prev)
        next.delete('person')
        next.delete('personName')
        return next
      },
      { replace: true },
    )

  // A changed address (a link, back/forward) moves the calendar.
  useEffect(() => {
    const api = ref.current?.getApi()
    if (!api) return
    const shown = zonedParts(api.view.currentStart, tz).date
    if (api.view.type !== FC_VIEW[view] || shown !== startOf(view, date, tz)) {
      api.changeView(FC_VIEW[view], date)
    }
  }, [view, date, tz])

  // The calendar moved: load its range and keep the address in step. The
  // address is written in an effect: the calendar reports its first dates
  // while it mounts, before navigation is possible.
  const [shown, setShown] = useState<{ view: CalendarViewKind; date: string } | null>(null)
  const datesSet = (info: DatesSetArg) => {
    setRange({ from: info.startStr, to: info.endStr })
    setShown({
      view: VIEW_OF[info.view.type] ?? 'week',
      date: zonedParts(info.view.currentStart, tz).date,
    })
  }
  useEffect(() => {
    if (!shown || (params.get('view') === shown.view && params.get('date') === shown.date)) return
    setParams(
      (prev) => {
        const next = new URLSearchParams(prev)
        next.set('view', shown.view)
        next.set('date', shown.date)
        return next
      },
      { replace: true },
    )
  }, [shown, params, setParams])

  const events = useMemo<EventInput[]>(
    () =>
      (records.data ?? []).map((r) => ({
        id: r.id,
        start: r.startsAt,
        end: r.endsAt,
        title: `${r.personName} · ${r.serviceName}`,
        // Colour by service; cancelled records are grey (calendar spec).
        classNames:
          r.status === 'cancelled' ? ['is-cancelled'] : [`ev-${serviceColor(r.serviceId)}`],
        extendedProps: { record: r },
      })),
    [records.data],
  )

  const api = () => ref.current?.getApi()
  const title = periodLabel(ofDate(view, startOf(view, date, tz), tz))

  return (
    <div className="calendar-view">
      <div className="calendar-toolbar">
        <div className="calendar-toolbar__nav">
          <button type="button" onClick={() => api()?.prev()} aria-label="Попередній">
            ‹
          </button>
          <button type="button" onClick={() => api()?.today()}>
            Сьогодні
          </button>
          <button type="button" onClick={() => api()?.next()} aria-label="Наступний">
            ›
          </button>
        </div>
        <h3 className="calendar-toolbar__title" aria-live="polite">
          {title}
        </h3>
        <div className="calendar-toolbar__views" role="group" aria-label="Вигляд">
          {(Object.keys(FC_VIEW) as CalendarViewKind[]).map((v) => (
            <button
              key={v}
              type="button"
              aria-pressed={v === view}
              onClick={() => api()?.changeView(FC_VIEW[v])}
            >
              {VIEW_LABEL[v]}
            </button>
          ))}
        </div>
      </div>
      {chosen && (
        <div className="calendar-hint" role="status">
          <span>Оберіть час для запису: {chosen.fullName}</span>
          <button type="button" onClick={forgetPerson}>
            Скасувати
          </button>
        </div>
      )}
      {narrow && view === 'day' && (
        <DayStrip
          date={date}
          today={todayIn(tz, now)}
          // Moves the calendar like the toolbar does; the address follows it.
          onPick={(d) => api()?.changeView(FC_VIEW.day, d)}
        />
      )}
      <FullCalendar
        ref={ref}
        plugins={[timeGridPlugin, dayGridPlugin, interactionPlugin, luxonPlugin]}
        timeZone={tz}
        locale={ukLocale}
        now={now?.toISOString()}
        initialView={FC_VIEW[view]}
        initialDate={date}
        headerToolbar={false}
        firstDay={1}
        allDaySlot={false}
        slotDuration="00:15:00"
        slotLabelInterval="01:00"
        slotLabelFormat={{ hour: '2-digit', minute: '2-digit', hour12: false }}
        scrollTime="08:00:00"
        nowIndicator
        // Overlapping records stand side by side (calendar spec «Перекриття»).
        slotEventOverlap={false}
        dayMaxEvents={3}
        moreLinkContent={(arg) => `+${arg.num}`}
        moreLinkClick="day"
        contentHeight={view === 'month' ? 'auto' : 640}
        events={events}
        datesSet={datesSet}
        dateClick={(info: DateClickArg) =>
          setEditor({ kind: 'new', start: slotStart(info, tz), anchor: pointAt(info.jsEvent) })
        }
        eventClick={(info: EventClickArg) => {
          info.jsEvent.preventDefault()
          setEditor({
            kind: 'edit',
            record: info.event.extendedProps.record as CalendarRecord,
            anchor: info.el.getBoundingClientRect(),
          })
        }}
        eventContent={(arg) => <EventLabel arg={arg} tz={tz} />}
      />
      {editor?.kind === 'new' && (
        <RecordEditor
          tz={tz}
          start={editor.start}
          person={chosen ?? undefined}
          onSaved={chosen ? forgetPerson : undefined}
          anchor={editor.anchor}
          onClose={() => setEditor(null)}
        />
      )}
      {editor?.kind === 'edit' && (
        <RecordEditor
          key={editor.record.id}
          tz={tz}
          record={editor.record}
          anchor={editor.anchor}
          onClose={() => setEditor(null)}
        />
      )}
    </div>
  )
}

function EventLabel({ arg, tz }: { arg: EventContentArg; tz: string }) {
  const r = arg.event.extendedProps.record as CalendarRecord
  const cancelled = r.status === 'cancelled'
  const time = zonedParts(r.startsAt, tz).time
  const label = `${time} ${r.personName} · ${r.serviceName}${cancelled ? ' · скасовано' : ''}`
  return (
    <button
      type="button"
      aria-label={label}
      className={cancelled ? 'cal-event is-cancelled' : 'cal-event'}
    >
      <span className="cal-event__time">{time}</span>{' '}
      <span className="cal-event__title">
        {r.personName} · {r.serviceName}
      </span>
      {cancelled && <span className="cal-event__status"> · скасовано</span>}
    </button>
  )
}

/** The first day the calendar shows for a view and any date inside it. */
function startOf(view: CalendarViewKind, date: string, tz: string): string {
  return zonedParts(ofDate(view, date, tz).from, tz).date
}

function pointAt(e: MouseEvent): DOMRect {
  return new DOMRect(e.clientX, e.clientY, 0, 0)
}
