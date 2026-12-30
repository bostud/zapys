import type { PortalTotals } from '../domain/totals'

export interface StatsApi {
  portal(): Promise<PortalTotals>
}
