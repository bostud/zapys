import { NavLink, Route, Routes } from 'react-router'
import { CalendarView } from './CalendarView'
import { ComparisonView } from './ComparisonView'
import { servicePath } from '../../../shared/routes'

type Props = {
  /** The organization's time zone. */
  tz: string
  /** For tests; defaults to the real clock. */
  now?: Date
}

/** «Календар»: the schedule (/calendar) and the comparison tab (/calendar/compare). */
export function CalendarSection({ tz, now }: Props) {
  return (
    <section className="section calendar">
      <h2>Календар</h2>
      <nav aria-label="Вкладки календаря" className="tabs">
        <NavLink to={servicePath('/calendar')} end>
          Календар
        </NavLink>
        <NavLink to={servicePath('/calendar/compare')}>Порівняння</NavLink>
      </nav>
      <Routes>
        <Route index element={<CalendarView tz={tz} now={now} />} />
        <Route path="compare" element={<ComparisonView tz={tz} now={now} />} />
      </Routes>
    </section>
  )
}
