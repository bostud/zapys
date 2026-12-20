// The user's theme choice, kept in this browser only (theme-preference spec).
// index.html carries a copy of resolveTheme + applyTheme that runs before the
// first paint; indexScript.test.ts keeps the two in step (dark-theme design D2).
import { darkTheme, theme } from '../ui/palette'

export const THEME_KEY = 'zapys.theme'
export const DARK_SCHEME = '(prefers-color-scheme: dark)'

export type ThemeChoice = 'light' | 'dark' | 'system'
export type ResolvedTheme = 'light' | 'dark'
export type ThemeStorage = Pick<Storage, 'getItem' | 'setItem' | 'removeItem'>

/** The browser bar colour of each theme (<meta name="theme-color">). */
export const THEME_COLOR: Record<ResolvedTheme, string> = {
  light: theme.primary,
  dark: darkTheme.bgFrom,
}

/** window.localStorage, or nothing where the browser forbids even reading it. */
export function browserStorage(): ThemeStorage | undefined {
  try {
    return window.localStorage
  } catch {
    return undefined
  }
}

/** The stored choice; nothing, anything unknown or a failing storage is «system». */
export function readChoice(store: ThemeStorage | undefined): ThemeChoice {
  try {
    const v = store?.getItem(THEME_KEY)
    return v === 'light' || v === 'dark' ? v : 'system'
  } catch {
    return 'system'
  }
}

/** Stores light or dark; «system» is stored as no choice. Failures are ignored. */
export function writeChoice(store: ThemeStorage | undefined, choice: ThemeChoice): void {
  try {
    if (choice === 'system') store?.removeItem(THEME_KEY)
    else store?.setItem(THEME_KEY, choice)
  } catch {
    // Private mode or storage off: the choice lasts while the page is open.
  }
}

export function resolveTheme(choice: ThemeChoice, prefersDark: boolean): ResolvedTheme {
  if (choice !== 'system') return choice
  return prefersDark ? 'dark' : 'light'
}

/** Shows `resolved`: tokens.css switches on data-theme; the browser bar follows. */
export function applyTheme(resolved: ResolvedTheme, doc: Document = document): void {
  doc.documentElement.dataset.theme = resolved
  doc.querySelector('meta[name="theme-color"]')?.setAttribute('content', THEME_COLOR[resolved])
}
