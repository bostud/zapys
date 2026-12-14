import type { ReactNode } from 'react'

/** One counter in a stat grid; render inside a <dl className="stat-grid">. */
export function StatCard({ label, value }: { label: string; value: ReactNode }) {
  return (
    <div className="stat">
      <dt>{label}</dt>
      <dd>{value}</dd>
    </div>
  )
}
