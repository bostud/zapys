import { type KeyboardEvent, useEffect, useId, useRef, useState } from 'react'
import type { ThemeChoice } from '../shared/theme/theme'
import { useTheme } from '../shared/theme/themeContext'

const OPTIONS: { value: ThemeChoice; label: string }[] = [
  { value: 'light', label: 'Світла' },
  { value: 'dark', label: 'Темна' },
  { value: 'system', label: 'Як у системі' },
]

// Arrow keys move between the items, wrapping; Home and End jump.
const MOVES: Record<string, (at: number, n: number) => number> = {
  ArrowDown: (at, n) => (at + 1) % n,
  ArrowUp: (at, n) => (at - 1 + n) % n,
  Home: () => 0,
  End: (_, n) => n - 1,
}

/**
 * The theme button in the header (theme-preference spec «Вибір теми»): a menu
 * of light, dark and the device's scheme, on every page, signed in or not.
 */
export function ThemeMenu() {
  const { choice, setChoice } = useTheme()
  const [open, setOpen] = useState(false)
  const root = useRef<HTMLDivElement>(null)
  const button = useRef<HTMLButtonElement>(null)
  const items = useRef<(HTMLButtonElement | null)[]>([])
  const menuId = useId()

  const close = () => {
    setOpen(false)
    button.current?.focus()
  }

  useEffect(() => {
    if (!open) return
    items.current[OPTIONS.findIndex((o) => o.value === choice)]?.focus()
    const onKey = (e: globalThis.KeyboardEvent) => {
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
  }, [open, choice])

  function onMenuKey(e: KeyboardEvent<HTMLDivElement>) {
    const move = MOVES[e.key]
    if (!move) return
    e.preventDefault()
    const at = items.current.indexOf(document.activeElement as HTMLButtonElement)
    items.current[move(at, OPTIONS.length)]?.focus()
  }

  return (
    <div className="theme-menu" ref={root}>
      <button
        ref={button}
        type="button"
        className="theme-menu__button"
        aria-label="Тема"
        aria-haspopup="menu"
        aria-expanded={open}
        aria-controls={open ? menuId : undefined}
        onClick={() => setOpen((v) => !v)}
      >
        <ThemeIcon choice={choice} />
      </button>
      {open && (
        <div
          className="theme-menu__list"
          id={menuId}
          role="menu"
          aria-label="Тема"
          onKeyDown={onMenuKey}
        >
          {OPTIONS.map((o, i) => (
            <button
              key={o.value}
              ref={(el) => {
                items.current[i] = el
              }}
              type="button"
              role="menuitemradio"
              aria-checked={choice === o.value}
              tabIndex={choice === o.value ? 0 : -1}
              onClick={() => {
                setChoice(o.value)
                close()
              }}
            >
              <ThemeIcon choice={o.value} />
              {o.label}
            </button>
          ))}
        </div>
      )}
    </div>
  )
}

/** Sun for light, moon for dark, a half-filled circle for the device's scheme. */
function ThemeIcon({ choice }: { choice: ThemeChoice }) {
  return (
    <svg
      className="theme-menu__icon"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="2"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
      focusable="false"
    >
      {choice === 'light' && (
        <>
          <circle cx="12" cy="12" r="4" />
          <path d="M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4" />
        </>
      )}
      {choice === 'dark' && <path d="M20 14.5A8 8 0 1 1 9.5 4a6.5 6.5 0 0 0 10.5 10.5z" />}
      {choice === 'system' && (
        <>
          <circle cx="12" cy="12" r="8.5" />
          <path d="M12 3.5a8.5 8.5 0 0 1 0 17z" fill="currentColor" />
        </>
      )}
    </svg>
  )
}
