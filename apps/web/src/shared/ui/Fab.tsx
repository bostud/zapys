import { useEffect, useId, useRef, useState } from 'react'
import { Link } from 'react-router'

type Action = { to: string; label: string }

/** Floating «+» button that opens a short menu of links (home page quick actions). */
export function Fab({ label, actions }: { label: string; actions: Action[] }) {
  const [open, setOpen] = useState(false)
  const root = useRef<HTMLDivElement>(null)
  const button = useRef<HTMLButtonElement>(null)
  const firstLink = useRef<HTMLAnchorElement>(null)
  const menuId = useId()

  useEffect(() => {
    if (!open) return
    firstLink.current?.focus()
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== 'Escape') return
      setOpen(false)
      button.current?.focus()
    }
    const onPointer = (e: PointerEvent) => {
      if (!root.current?.contains(e.target as Node)) setOpen(false)
    }
    document.addEventListener('keydown', onKey)
    document.addEventListener('pointerdown', onPointer)
    return () => {
      document.removeEventListener('keydown', onKey)
      document.removeEventListener('pointerdown', onPointer)
    }
  }, [open])

  return (
    <div className="fab" ref={root}>
      {open && (
        <ul className="fab__menu" id={menuId}>
          {actions.map((a, i) => (
            <li key={a.to}>
              <Link to={a.to} ref={i === 0 ? firstLink : undefined} onClick={() => setOpen(false)}>
                {a.label}
              </Link>
            </li>
          ))}
        </ul>
      )}
      <button
        ref={button}
        type="button"
        className="fab__button"
        aria-label={label}
        aria-expanded={open}
        aria-controls={open ? menuId : undefined}
        onClick={() => setOpen((v) => !v)}
      >
        <svg
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          strokeWidth="2.4"
          strokeLinecap="round"
          aria-hidden="true"
        >
          <path d="M12 5v14M5 12h14" />
        </svg>
      </button>
    </div>
  )
}
