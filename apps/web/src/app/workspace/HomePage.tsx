import { todayIn } from '../../modules/calendar/application/time'
import { useRecords } from '../../modules/calendar/ui/queries'
import { useSalesList } from '../../modules/sales/ui/queries'
import { useServicesList } from '../../modules/services/ui/queries'
import { useStorageList } from '../../modules/storage/ui/queries'
import { servicePath } from '../../shared/routes'
import { Fab } from '../../shared/ui/Fab'
import { Tile } from '../../shared/ui/Tile'
import { SettingsIcon } from './icons'
import { PeriodSummary } from './PeriodSummary'
import { TodayAgenda } from './TodayAgenda'
import { todayRange } from './agenda'
import { sections } from './sections'

type Props = { tz: string; now?: Date }

// Icon tints per module, so tiles are told apart at a glance.
const tints: Record<string, { bg: string; ink: string }> = {
  calendar: tint(1),
  people: tint(2),
  services: tint(0),
  storage: tint(3),
  sales: tint(4),
  expenses: tint(5),
  finance: tint(6),
  settings: { bg: 'var(--color-cancelled-bg)', ink: 'var(--color-cancelled-text)' },
}

// CSS variables rather than hex values, so the tints follow the theme.
function tint(i: number) {
  return { bg: `var(--event-${i}-bg)`, ink: `var(--event-${i}-edge)` }
}

/**
 * The workspace home page (home-dashboard spec): today's records, the
 * calendar summary of the chosen period, then every module as a tile with a
 * counter.
 */
export function HomePage({ tz, now = new Date() }: Props) {
  const today = todayIn(tz, now)
  const counts = useCounts(tz, today)
  const modules = [
    ...sections.map(({ id, path, title, icon }) => ({ id, path, title, icon })),
    { id: 'settings', path: '/settings', title: 'Налаштування', icon: SettingsIcon },
  ]

  return (
    <section className="section home">
      <div className="home__head">
        <h2>Головна</h2>
        <TodayChip date={today} />
      </div>
      <TodayAgenda tz={tz} now={now} today={today} />
      <PeriodSummary tz={tz} now={now} today={today} />
      <ul className="tile-grid" aria-label="Модулі">
        {modules.map((m) => (
          <li key={m.id}>
            <Tile
              to={servicePath(m.path)}
              title={m.title}
              icon={m.icon}
              count={counts[m.id]}
              tint={tints[m.id]}
            />
          </li>
        ))}
      </ul>
      <Fab
        label="Швидкі дії"
        actions={[
          { to: servicePath(`/calendar?view=day&date=${today}`), label: 'Новий запис' },
          { to: servicePath('/people/new'), label: 'Нова людина' },
          { to: servicePath('/sales/new'), label: 'Новий продаж' },
        ]}
      />
    </section>
  )
}

/** Counters of the tiles; a counter that is loading or failed is left out. */
function useCounts(tz: string, today: string): Record<string, number | undefined> {
  // Same range, so the same query, as the «Сьогодні» block.
  const records = useRecords(todayRange(today, tz))
  const services = useServicesList({})
  const storage = useStorageList({})
  const sales = useSalesList({ period: 'day', date: today })
  return {
    calendar: records.data?.filter((r) => r.status !== 'cancelled').length,
    services: services.data?.items.length,
    storage: storage.data?.items.length,
    sales: sales.data?.totals.count,
  }
}

const weekday = new Intl.DateTimeFormat('uk', { weekday: 'short', timeZone: 'UTC' })

/** «Чт 14»: today's short weekday and day of month. */
function TodayChip({ date }: { date: string }) {
  const [y, m, d] = date.split('-').map(Number)
  const day = weekday.format(new Date(Date.UTC(y!, m! - 1, d!)))
  return (
    <time className="chip" dateTime={date}>
      <span className="chip__top">{day.charAt(0).toLocaleUpperCase('uk') + day.slice(1)}</span>{' '}
      <span className="chip__main">{d}</span>
    </time>
  )
}
