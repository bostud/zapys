type Props = {
  /** The day shown (YYYY-MM-DD). */
  date: string
  /** Today in the organization's time zone (YYYY-MM-DD). */
  today: string
  onPick: (date: string) => void
}

const weekday = new Intl.DateTimeFormat('uk', { weekday: 'short', timeZone: 'UTC' })

/** The week of the shown day, Monday first, above the day view on phones. */
export function DayStrip({ date, today, onPick }: Props) {
  return (
    <div className="day-strip" role="group" aria-label="Дні тижня">
      {weekOf(date).map((d) => {
        const at = utc(d)
        const name = weekday.format(at)
        return (
          <button
            key={d}
            type="button"
            className="day-strip__day"
            aria-pressed={d === date}
            aria-current={d === today ? 'date' : undefined}
            onClick={() => onPick(d)}
          >
            <span className="day-strip__name">
              {name.charAt(0).toLocaleUpperCase('uk') + name.slice(1)}
            </span>{' '}
            <span className="day-strip__num">{at.getUTCDate()}</span>
          </button>
        )
      })}
    </div>
  )
}

function utc(date: string): Date {
  const [y, m, d] = date.split('-').map(Number)
  return new Date(Date.UTC(y!, m! - 1, d!))
}

function weekOf(date: string): string[] {
  const day = utc(date)
  const monday = day.getUTCDate() - ((day.getUTCDay() + 6) % 7)
  return Array.from({ length: 7 }, (_, i) =>
    new Date(Date.UTC(day.getUTCFullYear(), day.getUTCMonth(), monday + i))
      .toISOString()
      .slice(0, 10),
  )
}
