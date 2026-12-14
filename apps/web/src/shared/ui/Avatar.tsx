import type { CSSProperties } from 'react'
import { initials } from './initials'

/** Round avatar with initials; decorative, the name is always shown next to it. */
export function Avatar({ name, size }: { name: string; size?: string }) {
  const style = size ? ({ '--avatar-size': size } as CSSProperties) : undefined
  return (
    <span className="avatar" aria-hidden="true" style={style}>
      {initials(name)}
    </span>
  )
}
