import type { CSSProperties, ReactNode } from 'react'
import { Link } from 'react-router'

type Props = {
  to: string
  title: string
  icon: () => ReactNode
  /** Short counter under the title; omitted while unknown. */
  count?: number
  /** Icon background and colour, e.g. a soft tint and its strong shade. */
  tint?: { bg: string; ink: string }
}

/** A large rounded module tile (home page). */
export function Tile({ to, title, icon: Icon, count, tint }: Props) {
  const style = tint
    ? ({ '--tile-tint': tint.bg, '--tile-ink': tint.ink } as CSSProperties)
    : undefined
  return (
    <Link to={to} className="tile" style={style}>
      <span className="tile__icon">
        <Icon />
      </span>
      <span className="tile__label">{title}</span>
      <span className="tile__count">{count === undefined ? '' : count}</span>
    </Link>
  )
}
