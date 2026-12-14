import { useSyncExternalStore } from 'react'

/** Phones: the layout switches at 768 px (bottom navigation, bottom sheets). */
export const NARROW = '(max-width: 767px)'

/** Whether a CSS media query matches; false where matchMedia is missing. */
export function useMediaQuery(query: string): boolean {
  return useSyncExternalStore(
    (onChange) => {
      if (typeof window.matchMedia !== 'function') return () => {}
      const mql = window.matchMedia(query)
      mql.addEventListener('change', onChange)
      return () => mql.removeEventListener('change', onChange)
    },
    () => typeof window.matchMedia === 'function' && window.matchMedia(query).matches,
    () => false,
  )
}
