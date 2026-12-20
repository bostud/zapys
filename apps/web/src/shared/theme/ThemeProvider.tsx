import { type ReactNode, useCallback, useLayoutEffect, useMemo, useState } from 'react'
import { useMediaQuery } from '../hooks/useMediaQuery'
import {
  applyTheme,
  browserStorage,
  DARK_SCHEME,
  readChoice,
  resolveTheme,
  type ThemeChoice,
  type ThemeStorage,
  writeChoice,
} from './theme'
import { ThemeContext } from './themeContext'

type Props = { children: ReactNode; storage?: ThemeStorage }

/**
 * The theme of the whole portal (theme-preference spec): the stored choice,
 * or the device scheme in «system», followed live. Independent of the session.
 */
export function ThemeProvider({ children, storage }: Props) {
  const [store] = useState(() => storage ?? browserStorage())
  const [choice, setState] = useState<ThemeChoice>(() => readChoice(store))
  const prefersDark = useMediaQuery(DARK_SCHEME)
  const resolved = resolveTheme(choice, prefersDark)

  // Before paint, so a switch never shows a frame of the other theme.
  useLayoutEffect(() => applyTheme(resolved), [resolved])

  const setChoice = useCallback(
    (next: ThemeChoice) => {
      writeChoice(store, next)
      setState(next)
    },
    [store],
  )
  const value = useMemo(() => ({ choice, resolved, setChoice }), [choice, resolved, setChoice])
  return <ThemeContext.Provider value={value}>{children}</ThemeContext.Provider>
}
