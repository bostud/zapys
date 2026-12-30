/** The totals of the whole portal, open to everyone (portal-stats spec). */
export type PortalTotals = {
  users: number
  organizations: number
  /** Calendar records of all organizations, cancelled and future ones included. */
  records: number
}
