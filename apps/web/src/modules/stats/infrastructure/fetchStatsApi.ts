import type { StatsApi } from '../application/ports'
import type { PortalTotals } from '../domain/totals'

const TIMEOUT_MS = 15_000

// Not through apiFetch: there any 401 ends the session, and an API that does
// not have this public endpoint yet answers 401.
export const fetchStatsApi: StatsApi = {
  async portal() {
    const res = await fetch(new URL('/api/stats', window.location.origin), {
      cache: 'no-store',
      signal: AbortSignal.timeout(TIMEOUT_MS),
    })
    if (!res.ok) throw new Error(`GET /api/stats: ${res.status}`)
    return (await res.json()) as PortalTotals
  },
}
