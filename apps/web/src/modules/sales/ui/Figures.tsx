import type { ReactNode } from 'react'

export type Figure = { label: string; value: ReactNode; loss?: boolean }

/** A labelled region of figures, e.g. a sale's sum, discount and profit. */
export function Figures({ label, figures }: { label: string; figures: Figure[] }) {
  return (
    <section aria-label={label}>
      <dl className="values">
        {figures.map((f) => (
          <div key={f.label}>
            <dt>{f.label}</dt>
            <dd className={f.loss ? 'is-loss' : undefined}>{f.value}</dd>
          </div>
        ))}
      </dl>
    </section>
  )
}
