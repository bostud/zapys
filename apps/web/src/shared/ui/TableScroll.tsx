import type { ReactNode } from 'react'

// A wide table scrolls inside this box, never the page. The box is focusable
// so a keyboard user can scroll it too.
export function TableScroll({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="table-scroll" role="region" aria-label={`Таблиця «${label}»`} tabIndex={0}>
      {children}
    </div>
  )
}
