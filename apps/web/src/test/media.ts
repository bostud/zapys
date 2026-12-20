import { vi } from 'vitest'

/**
 * A fake window.matchMedia (jsdom has none) answering the colour-scheme query;
 * `setDark` switches the device scheme and notifies listeners, like a phone
 * going dark in the evening. Other queries never match.
 */
export function fakeColorScheme(initiallyDark: boolean) {
  let dark = initiallyDark
  const listeners = new Set<() => void>()
  const isScheme = (q: string) => q.includes('prefers-color-scheme: dark')
  vi.stubGlobal('matchMedia', (query: string) => ({
    get matches() {
      return isScheme(query) && dark
    },
    media: query,
    addEventListener: (_: string, fn: () => void) => isScheme(query) && listeners.add(fn),
    removeEventListener: (_: string, fn: () => void) => listeners.delete(fn),
  }))
  return {
    setDark(next: boolean) {
      dark = next
      for (const fn of [...listeners]) fn()
    },
  }
}

/** An in-memory Storage; `broken` makes every call throw, like a locked-down browser. */
export function memoryStorage(initial: Record<string, string> = {}, broken = false) {
  const data = new Map(Object.entries(initial))
  const guard = () => {
    if (broken) throw new DOMException('denied', 'SecurityError')
  }
  return {
    data,
    getItem: (k: string) => (guard(), data.get(k) ?? null),
    setItem: (k: string, v: string) => (guard(), void data.set(k, v)),
    removeItem: (k: string) => (guard(), void data.delete(k)),
  }
}
