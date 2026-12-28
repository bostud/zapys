import { useEffect, useRef, useState } from 'react'

type Write<T> = (next: T, options: { replace: boolean }) => void

/**
 * Fields kept in the page address. Typing changes the draft at once and the
 * address after a pause; when the address changes by itself (Back, a link),
 * the draft follows it.
 */
export function useAddressDraft<T extends Record<string, string>>(
  address: T,
  write: Write<T>,
  ms = 250,
) {
  const key = JSON.stringify(address)
  const [draft, setDraft] = useState(address)
  const [seen, setSeen] = useState(key)
  // The last address written from here: its arrival must not undo newer typing.
  const [own, setOwn] = useState(key)
  if (key !== seen) {
    setSeen(key)
    if (key !== own) {
      setOwn(key)
      setDraft(address)
    }
  }

  const latest = useRef(draft)
  const timer = useRef<ReturnType<typeof setTimeout>>(undefined)
  useEffect(() => {
    latest.current = draft
  }, [draft])
  useEffect(() => () => clearTimeout(timer.current), [])

  /** Typing: the address follows after a pause. */
  const edit = (next: T) => {
    clearTimeout(timer.current)
    setDraft(next)
    timer.current = setTimeout(() => {
      if (latest.current !== next) return
      setOwn(JSON.stringify(next))
      write(next, { replace: true })
    }, ms)
  }
  /** A button: the address changes now. */
  const apply = (next: T) => {
    clearTimeout(timer.current)
    setDraft(next)
    setOwn(JSON.stringify(next))
    write(next, { replace: false })
  }
  return { draft, edit, apply }
}
