import { useEffect, useState } from 'react'
import { formatCount } from '../../../shared/format/count'
import { StatCard } from '../../../shared/ui/StatCard'
import type { StatsApi } from '../application/ports'
import type { PortalTotals } from '../domain/totals'

const cards: [keyof PortalTotals, string][] = [
  ['users', 'Користувачів'],
  ['organizations', 'Організацій'],
  ['records', 'Записів'],
]

/**
 * «Zapys у цифрах» on the service page (service-landing spec). Decoration for
 * a visitor, so a failure hides the block instead of reporting an error.
 *
 * Asks the API itself rather than through React Query: the page shows up while
 * the session is still being checked, and ClearQueriesOnSignOut would drop the
 * running query of every guest, leaving the dashes for good.
 */
export function PortalStats({ api }: { api: StatsApi }) {
  const [totals, setTotals] = useState<PortalTotals | 'loading' | 'failed'>('loading')

  useEffect(() => {
    let active = true
    api.portal().then(
      (t) => {
        if (active) setTotals(t)
      },
      () => {
        if (active) setTotals('failed')
      },
    )
    return () => {
      active = false
    }
  }, [api])

  if (totals === 'failed') return null
  return (
    <section className="landing__stats" aria-labelledby="landing-stats">
      <h3 id="landing-stats">Zapys у цифрах</h3>
      <dl className="stat-grid">
        {cards.map(([key, label]) => (
          <StatCard
            key={key}
            label={label}
            value={totals === 'loading' ? '—' : formatCount(totals[key])}
          />
        ))}
      </dl>
    </section>
  )
}
